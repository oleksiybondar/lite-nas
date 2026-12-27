#!/usr/bin/env bash

if [ -n "${LITE_NAS_COMMON_LOADED:-}" ]; then
	return 0
fi
readonly LITE_NAS_COMMON_LOADED=1

COMMON_SOURCE="${BASH_SOURCE[0]}"
if command -v realpath >/dev/null 2>&1; then
	COMMON_SOURCE="$(realpath "$COMMON_SOURCE")"
fi

COMMON_DIR="$(cd "$(dirname "$COMMON_SOURCE")" && pwd)"
export LITE_NAS_REPO_ROOT="${LITE_NAS_REPO_ROOT:-$(cd "$COMMON_DIR/../.." && pwd)}"

# Refresh AIDE's immutable image-layer inventory after an approved Docker
# image load or build. The integrity deployment creates the drop-in directory
# when AIDE is installed later in a local build flow.
deploy.refreshDockerAideRules() {
	[ -d /etc/aide/aide.conf.d ] || return 0
	python3 "$LITE_NAS_REPO_ROOT/scripts/deploy/refresh-docker-aide-rules.py"
}

# shellcheck disable=SC1091
source "$COMMON_DIR/logger.sh"
# shellcheck disable=SC1091
source "$COMMON_DIR/sudo-guard.sh"
# shellcheck disable=SC1091
source "$COMMON_DIR/tool-paths.sh"
# shellcheck disable=SC1091
source "$COMMON_DIR/go-modules.sh"
# shellcheck disable=SC1091
source "$COMMON_DIR/args.sh"
# shellcheck disable=SC1091
source "$COMMON_DIR/build.sh"
# shellcheck disable=SC1091
source "$COMMON_DIR/packaging.sh"
# shellcheck disable=SC1091
source "$COMMON_DIR/package-version.sh"

# Install an executable without ever touching an existing target on failure.
#
# Usage: deploy.installExecutable SOURCE TARGET [OWNER GROUP]
#
# When SOURCE and TARGET resolve to the same file (running from an installed
# .deb, where PACKAGE_ROOT is /usr/libexec/lite-nas) only ownership and mode are
# normalized. Otherwise the file is staged next to TARGET and renamed into
# place, so a failed copy never truncates or removes a working executable.
deploy.installExecutable() {
	local source_file="$1"
	local target_file="$2"
	local owner="${3:-root}"
	local group="${4:-root}"
	local staged_file=""

	if [ ! -f "$source_file" ]; then
		log.error "Missing executable: $source_file"
		return 1
	fi
	if [ -e "$target_file" ] && [ "$(realpath -- "$source_file")" = "$(realpath -m -- "$target_file")" ]; then
		chown "$owner:$group" "$target_file" && chmod 0755 "$target_file"
		return $?
	fi
	install -d -m 0755 "$(dirname -- "$target_file")" || return 1
	staged_file="$(mktemp "$target_file.XXXXXX")" || return 1
	if ! install -m 0755 -o "$owner" -g "$group" -- "$source_file" "$staged_file" ||
		! mv -f -- "$staged_file" "$target_file"; then
		rm -f -- "$staged_file"
		return 1
	fi
}

# Run a generator and atomically install its output as a regular file.
# Usage: deploy.installGeneratedFile TARGET MODE COMMAND [ARGUMENT ...]
deploy.installGeneratedFile() {
	local target="$1" mode="$2" directory staged
	shift 2
	directory="$(dirname -- "$target")" || return 1
	if { [ ! -d "$directory" ] && ! install -d -m 0755 -- "$directory"; } ||
		! staged="$(mktemp -- "$target.XXXXXX")"; then
		log.error "Could not stage generated file $target."
		return 1
	fi
	if ! "$@" >"$staged" || ! chmod "$mode" "$staged" || ! mv -fT -- "$staged" "$target"; then
		rm -f -- "$staged"
		log.error "Could not install generated file $target."
		return 1
	fi
}

# Install an INI service config, retaining local values and adding new keys.
deploy.installMergedConfig() {
	local source_file="$1"
	local target_file="$2"
	local owner="$3"
	local group="$4"
	local merged_file=""

	if [ ! -f "$target_file" ]; then
		install -D -m 0640 -o "$owner" -g "$group" "$source_file" "$target_file"
		return
	fi

	merged_file="$(mktemp)"
	if ! awk -f "$COMMON_DIR/merge-ini-config.awk" -- "$source_file" "$target_file" >"$merged_file"; then
		rm -f "$merged_file"
		return 1
	fi
	if ! install -D -m 0640 -o "$owner" -g "$group" "$merged_file" "$target_file"; then
		rm -f "$merged_file"
		return 1
	fi
	rm -f "$merged_file"
}

deploy.hasUsableSystemd() {
	command -v systemctl >/dev/null 2>&1 &&
		[ -d /run/systemd/system ] &&
		systemctl show-environment >/dev/null 2>&1
}

deploy.hasServiceCommand() {
	command -v service >/dev/null 2>&1
}

deploy.ensureSystemGroup() {
	local group_name="$1"
	local group_description="${2:-system group}"

	if getent group "$group_name" >/dev/null 2>&1; then
		return 0
	fi

	log.info "Creating ${group_description}: $group_name"
	groupadd --system "$group_name"
}

deploy.validateSudoersDropIn() {
	local sudoers_file="$1"

	visudo -c -f "$sudoers_file" >/dev/null
}

deploy.installSudoersTemplate() {
	local source_template="$1"
	local target_file="$2"

	install -d -m 0750 -o root -g root "$(dirname "$target_file")"
	install -m 0440 -o root -g root "$source_template" "$target_file"
	deploy.validateSudoersDropIn "$target_file"
}

# Runs a command with stderr suppressed on success and replayed on failure.
command.quietStderrUnlessFailure() {
	local stderr_file
	local exit_code=0

	stderr_file="$(mktemp)"
	if "$@" 2>"$stderr_file"; then
		rm -f "$stderr_file"
		return 0
	else
		exit_code=$?
	fi

	if [ -s "$stderr_file" ]; then
		cat "$stderr_file" >&2
	fi
	rm -f "$stderr_file"
	return "$exit_code"
}

deploy.reportServiceActivationFailure() {
	local service="$1" action="$2"

	log.error "Failed to $action systemd unit: $service"
	systemctl --no-pager --full status -- "$service" >&2 || true
	if command -v journalctl >/dev/null 2>&1; then
		log.info "Recent journal entries for $service:"
		journalctl --no-pager --unit="$service" --lines=40 --output=short-precise >&2 || true
	fi
}

deploy.enableAndRefreshService() {
	local service="${1:-}"
	local activation_action

	if [[ ! "$service" =~ ^[A-Za-z0-9][A-Za-z0-9_.@:-]*$ ]]; then
		log.error "Invalid service unit name: $service"
		return 2
	fi

	if deploy.hasUsableSystemd; then
		if [ "${LITE_NAS_SYSTEMD_UNITS_RELOADED:-0}" != "1" ]; then
			log.info "Reloading systemd unit definitions before activating $service."
			if ! systemctl daemon-reload; then
				log.error "Failed to reload systemd unit definitions before activating $service."
				return 1
			fi
		fi

		log.info "Enabling systemd unit: $service"
		if ! systemctl enable -- "$service"; then
			deploy.reportServiceActivationFailure "$service" "enable"
			return 1
		fi

		if systemctl is-active --quiet -- "$service"; then
			activation_action=restart
		else
			activation_action=start
		fi

		log.info "Attempting to $activation_action systemd unit: $service"
		if ! systemctl "$activation_action" -- "$service"; then
			deploy.reportServiceActivationFailure "$service" "$activation_action"
			return 1
		fi

		if ! systemctl is-active --quiet -- "$service"; then
			deploy.reportServiceActivationFailure "$service" "verify the active state of"
			return 1
		fi

		log.info "Systemd unit is active after deployment: $service"
		return 0
	fi

	if deploy.hasServiceCommand; then
		if command.quietStderrUnlessFailure service "$service" restart >/dev/null; then
			log.info "Restarted service with the compatibility manager: $service"
			return 0
		fi

		log.warn "Compatibility service command could not restart $service; continuing without systemd."
		return 0
	fi

	log.warn "No usable service manager is available for $service; skipping enable/start."
}

# Migrate packaged CLI endpoints while preserving administrator-supplied brokers.
deploy.migrateCLINatsConfig() {
	local config_file="$1"
	local endpoint=tls://lite-nas-nats:4222
	local socket=/run/lite-nas-cli-nats/broker.sock
	[ -f "$config_file" ] || return 0
	if grep -Eq '^url=(tls|nats)://127\.0\.0\.1:4222$' "$config_file"; then
		sed -E -i "/^\[messaging\]$/,/^\[/ s@^url=(tls|nats)://127\.0\.0\.1:4222\$@url=$endpoint@" "$config_file" || return 1
	fi
	if grep -Fxq "url=$endpoint" "$config_file"; then
		if ! grep -q '^unix_socket=' "$config_file"; then
			sed -i "/^\[messaging\]$/a unix_socket=$socket" "$config_file"
		fi
	else
		sed -i "/^\[messaging\]$/,/^\[/ { \@^unix_socket=$socket\$@d; }" "$config_file"
	fi
}
