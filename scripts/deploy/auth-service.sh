#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"

readonly LITE_NAS_AUTH_SERVICE_NAME="${LITE_NAS_AUTH_SERVICE_NAME:-lite-nas-auth}"
readonly LITE_NAS_AUTH_CONFIG_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly LITE_NAS_AUTH_BINARY_TARGET="${LITE_NAS_AUTH_BINARY_TARGET:-/usr/libexec/lite-nas/auth-service}"
readonly LITE_NAS_AUTH_CONFIG_DIR="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
readonly LITE_NAS_AUTH_CONFIG_SOURCE="${LITE_NAS_AUTH_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/auth.conf}"
readonly LITE_NAS_AUTH_CONFIG_TARGET="${LITE_NAS_AUTH_CONFIG_TARGET:-$LITE_NAS_AUTH_CONFIG_DIR/auth.conf}"
readonly LITE_NAS_AUTH_UNIT_TEMPLATE="${LITE_NAS_AUTH_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-auth.service}"
readonly LITE_NAS_AUTH_UNIT_TARGET="${LITE_NAS_AUTH_UNIT_TARGET:-/etc/systemd/system/lite-nas-auth.service}"
readonly LITE_NAS_AUTH_PAM_TEMPLATE="${LITE_NAS_AUTH_PAM_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/pam.d/litenas-auth}"
readonly LITE_NAS_AUTH_PAM_TARGET="${LITE_NAS_AUTH_PAM_TARGET:-/etc/pam.d/litenas-auth}"
readonly LITE_NAS_AUTH_PAM_PROFILE_DIR="${LITE_NAS_AUTH_PAM_PROFILE_DIR:-/usr/share/pam-configs}"
readonly LITE_NAS_AUTH_SECURITY_DIR="${LITE_NAS_AUTH_SECURITY_DIR:-/etc/security}"
readonly LITE_NAS_AUTH_LOG_DIR="${LITE_NAS_AUTH_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_AUTH_LOG_FILE="${LITE_NAS_AUTH_LOG_FILE:-$LITE_NAS_AUTH_LOG_DIR/auth-service.log}"
readonly LITE_NAS_AUTH_LEGACY_LOG_FILE="/var/lib/lite-nas/auth-service.log"

deploy.authService.usage() {
	cat <<'MSG'
Usage: scripts/deploy-auth-service.sh [options]

Options:
  --binary PATH       Install an existing binary instead of building one.
  --no-start          Install files but do not enable or start the service.
  --skip-bootstrap    Install files without running LiteNAS bootstrap first.
  -h, --help          Show this help.
MSG
}

deploy.authService.requireTools() {
	local tool
	local tools=(
		getent
		grep
		groupadd
		useradd
		id
		install
		pam-auth-update
		cat
		chmod
		chown
		setfacl
		realpath
		rm
		systemctl
		touch
		apparmor_parser
		mktemp
	)

	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required system tooling and retry."
	done
}

deploy.authService.ensureConfigGroup() {
	if getent group "$LITE_NAS_AUTH_CONFIG_GROUP" >/dev/null 2>&1; then
		return 0
	fi

	log.info "Creating system group: $LITE_NAS_AUTH_CONFIG_GROUP"
	groupadd --system "$LITE_NAS_AUTH_CONFIG_GROUP"
}

# Keep a dedicated host identity for auth credentials even though PAM runs as root.
deploy.authService.ensureServiceAccount() {
	local user=lite-nas-auth-service
	if ! getent group "$user" >/dev/null; then groupadd --system "$user"; fi
	if ! id "$user" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid "$user" "$user"
	fi
}

deploy.authService.installBinary() {
	local source_binary="$1"
	local target_dir

	if [ ! -f "$source_binary" ]; then
		log.error "Missing auth-service binary: $source_binary"
		exit 1
	fi

	target_dir="$(dirname "$LITE_NAS_AUTH_BINARY_TARGET")"
	install -d -m 0755 "$target_dir"

	if [ "$(realpath "$source_binary")" = "$(realpath -m "$LITE_NAS_AUTH_BINARY_TARGET")" ]; then
		chmod 0755 "$LITE_NAS_AUTH_BINARY_TARGET"
		return 0
	fi

	install -m 0755 "$source_binary" "$LITE_NAS_AUTH_BINARY_TARGET"
}

deploy.authService.installConfig() {
	if [ ! -f "$LITE_NAS_AUTH_CONFIG_SOURCE" ]; then
		log.error "Missing auth-service config source: $LITE_NAS_AUTH_CONFIG_SOURCE"
		exit 1
	fi

	install -d -m 0711 -o root -g "$LITE_NAS_AUTH_CONFIG_GROUP" "$LITE_NAS_AUTH_CONFIG_DIR"
	deploy.installMergedConfig "$LITE_NAS_AUTH_CONFIG_SOURCE" "$LITE_NAS_AUTH_CONFIG_TARGET" root "$LITE_NAS_AUTH_CONFIG_GROUP"
	if ! grep -Fxq 'output=file' "$LITE_NAS_AUTH_CONFIG_TARGET" ||
		! grep -Fxq 'file_path=/var/log/lite-nas/auth-service.log' "$LITE_NAS_AUTH_CONFIG_TARGET"; then
		log.error "Auth Service logging must use its single mounted host log file."
		return 1
	fi
}

deploy.authService.installLogTarget() {
	install -d -m 0751 -o root -g "$LITE_NAS_AUTH_CONFIG_GROUP" "$LITE_NAS_AUTH_LOG_DIR"
	if [ -L "$LITE_NAS_AUTH_LOG_FILE" ] || { [ -e "$LITE_NAS_AUTH_LOG_FILE" ] && [ ! -f "$LITE_NAS_AUTH_LOG_FILE" ]; }; then
		log.error "Expected a regular auth-service log file: $LITE_NAS_AUTH_LOG_FILE"
		return 1
	fi

	if [ -f "$LITE_NAS_AUTH_LEGACY_LOG_FILE" ]; then
		if [ ! -f "$LITE_NAS_AUTH_LOG_FILE" ]; then
			install -m 0640 -o root -g root "$LITE_NAS_AUTH_LEGACY_LOG_FILE" "$LITE_NAS_AUTH_LOG_FILE"
		else
			cat "$LITE_NAS_AUTH_LEGACY_LOG_FILE" >>"$LITE_NAS_AUTH_LOG_FILE"
		fi
		rm -f "$LITE_NAS_AUTH_LEGACY_LOG_FILE"
	fi

	if [ ! -f "$LITE_NAS_AUTH_LOG_FILE" ]; then
		install -m 0640 -o root -g root /dev/null "$LITE_NAS_AUTH_LOG_FILE"
	fi

	chown root:root "$LITE_NAS_AUTH_LOG_FILE"
	chmod 0640 "$LITE_NAS_AUTH_LOG_FILE"
	if getent passwd syslog >/dev/null; then
		setfacl -m u:syslog:r "$LITE_NAS_AUTH_LOG_FILE" || return 1
	fi
}

# Container state remains on the host and is owned by the root PAM runtime.
deploy.authService.installStateTarget() {
	if [ -L /var/lib/lite-nas-auth ] || { [ -e /var/lib/lite-nas-auth ] && [ ! -d /var/lib/lite-nas-auth ]; }; then
		log.error "Expected a real auth-service state directory."
		return 1
	fi
	install -d -m 0700 -o root -g root /var/lib/lite-nas-auth
}

# The image carries the Go process and PAM modules; the host supplies policy.
deploy.authService.installContainer() {
	local binary="$1"
	local should_start="$2"
	local image_archive="${3:-}"
	local build_dir cache_dir host_path
	local profile_source="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/usr.libexec.lite-nas.auth-container"
	local profile_target=/etc/apparmor.d/usr.libexec.lite-nas.auth-container
	for host_path in /etc/pam.d/litenas-auth /etc/passwd /etc/group /etc/shadow /etc/login.defs; do
		if [ ! -f "$host_path" ] || [ -L "$host_path" ]; then
			log.error "Required regular host PAM or account file is missing: $host_path"
			return 1
		fi
	done
	for host_path in /var/cache/cracklib /var/lib/faillock; do
		if [ ! -d "$host_path" ] || [ -L "$host_path" ]; then
			log.error "Required host PAM directory is missing: $host_path"
			return 1
		fi
	done
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		log.requireCommand docker "Install Docker before deploying auth-service."
		if [ -n "$image_archive" ]; then
			[ -f "$image_archive" ] || {
				log.error "Missing auth-service image archive: $image_archive"
				return 1
			}
			docker load "--input=$image_archive" || return 1
		else
			build_dir="$(mktemp -d)" || return 1
			if ! install -m 0755 -- "$binary" "$build_dir/auth-service" ||
				! docker build --tag lite-nas/lite-nas-base:1.0.0 --file "$LITE_NAS_REPO_ROOT/docker/lite-nas-base/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/lite-nas-base" ||
				! docker build --tag lite-nas/auth-service:local --file "$LITE_NAS_REPO_ROOT/docker/auth-service/Dockerfile" "$build_dir"; then
				rm -rf "$build_dir"
				return 1
			fi
			rm -rf "$build_dir"
		fi
		deploy.refreshDockerAideRules || return 1
	fi
	cache_dir="$(mktemp -d)" || return 1
	install -D -m 0644 -- "$profile_source" "$profile_target" || return 1
	if ! apparmor_parser -Q -W -L "$cache_dir" -I /etc/apparmor.d "$profile_target"; then
		rm -rf "$cache_dir"
		return 1
	fi
	rm -rf "$cache_dir"
	if [ "$should_start" = 1 ]; then apparmor_parser -r -I /etc/apparmor.d "$profile_target" || return 1; fi
}

deploy.authService.installUnitFile() {
	if [ ! -f "$LITE_NAS_AUTH_UNIT_TEMPLATE" ]; then
		log.error "Missing systemd unit template: $LITE_NAS_AUTH_UNIT_TEMPLATE"
		exit 1
	fi

	install -D -m 0644 "$LITE_NAS_AUTH_UNIT_TEMPLATE" "$LITE_NAS_AUTH_UNIT_TARGET"
}

deploy.authService.installPAMService() {
	if [ ! -f "$LITE_NAS_AUTH_PAM_TEMPLATE" ]; then
		log.error "Missing PAM template: $LITE_NAS_AUTH_PAM_TEMPLATE"
		exit 1
	fi

	install -D -m 0644 "$LITE_NAS_AUTH_PAM_TEMPLATE" "$LITE_NAS_AUTH_PAM_TARGET"
}

# installPAMPolicy enables the host-wide faillock stack through Debian's
# managed PAM profiles and installs the shared password and lockout settings.
deploy.authService.installPAMPolicy() {
	local profile
	for profile in lite-nas-faillock-preauth lite-nas-faillock-authfail; do
		install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/usr/share/pam-configs/$profile" \
			"$LITE_NAS_AUTH_PAM_PROFILE_DIR/$profile"
	done
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/security/pwquality.conf" \
		"$LITE_NAS_AUTH_SECURITY_DIR/pwquality.conf"
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/security/faillock.conf" \
		"$LITE_NAS_AUTH_SECURITY_DIR/faillock.conf"
	install -d -o root -g root -m 0755 /var/lib/faillock
	pam-auth-update --package --enable lite-nas-faillock-preauth lite-nas-faillock-authfail
	if ! grep -Fq 'pam_faillock.so preauth' /etc/pam.d/common-auth ||
		! grep -Fq 'pam_faillock.so authfail' /etc/pam.d/common-auth ||
		! grep -Fq 'pam_faillock.so' /etc/pam.d/common-account ||
		! grep -Fq 'pam_pwquality.so' /etc/pam.d/common-password; then
		log.error "PAM policy was not installed in the host common stacks"
		exit 1
	fi
}

deploy.authService.enableAndStart() {
	deploy.enableAndRefreshService "$LITE_NAS_AUTH_SERVICE_NAME.service"
}

deploy.authService.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-}"

	deploy.authService.ensureConfigGroup || return 1
	deploy.authService.ensureServiceAccount || return 1
	deploy.authService.installBinary "$source_binary" || return 1
	deploy.authService.installConfig || return 1
	deploy.authService.installLogTarget || return 1
	deploy.authService.installStateTarget || return 1
	deploy.authService.installUnitFile || return 1
	deploy.authService.installPAMService || return 1
	deploy.authService.installPAMPolicy || return 1
	deploy.authService.installContainer "$source_binary" "$should_start" "$image_archive" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.authService.enableAndStart
		return 0
	fi

	log.info "Skipping auth-service enable/start."
}
