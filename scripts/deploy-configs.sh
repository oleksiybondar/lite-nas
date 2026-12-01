#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/normalize-etc-permissions.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/restart-affected-services.sh"

source_dir="$LITE_NAS_REPO_ROOT/configs/etc"
target_dir="${LITE_NAS_ETC_TARGET:-/etc}"
restart_services=1
manage_nats_config=1

usage() {
	cat <<'MSG'
Usage: scripts/deploy-configs.sh [options]

Options:
  --source-dir PATH  Source etc config directory. Defaults to configs/etc.
  --target-dir PATH  Target etc directory. Defaults to /etc.
  --no-nats-config   Keep the current NATS configuration unchanged.
  --no-restart       Deploy files without restarting affected services.
  -h, --help         Show this help.
MSG
}

require_option_value() {
	local option="$1"
	local value="${2:-}"

	if [ -z "$value" ]; then
		log.error "Missing value for $option"
		usage >&2
		exit 2
	fi
}

while [ "$#" -gt 0 ]; do
	case "$1" in
	--source-dir)
		require_option_value "$1" "${2:-}"
		source_dir="${2:-}"
		shift 2
		;;
	--target-dir)
		require_option_value "$1" "${2:-}"
		target_dir="${2:-}"
		shift 2
		;;
	--no-restart)
		restart_services=0
		shift
		;;
	--no-nats-config)
		manage_nats_config=0
		shift
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		log.error "Unknown option: $1"
		usage >&2
		exit 2
		;;
	esac
done

sudo.guard.requireRoot "scripts/deploy-configs.sh"

require_directory() {
	local path="$1"
	local description="$2"

	if [ ! -d "$path" ]; then
		log.error "Missing $description directory: $path"
		exit 1
	fi
}

require_directory "$source_dir" "source"
require_directory "$target_dir" "target"

kill_helper_source="$LITE_NAS_REPO_ROOT/scripts/helpers/lite-nas-kill-pid.sh"
kill_helper_target="${LITE_NAS_KILL_HELPER_TARGET:-/usr/libexec/lite-nas/lite-nas-kill-pid}"
if [ ! -f "$kill_helper_source" ]; then
	log.error "Missing service-admin kill helper: $kill_helper_source"
	exit 1
fi
install -D -o root -g root -m 0755 "$kill_helper_source" "$kill_helper_target"

validate_sudoers_drop_ins() {
	local sudoers_dir="$1"
	local validated_any=0
	local sudoers_file

	if [ ! -d "$sudoers_dir" ]; then
		return 0
	fi

	log.requireCommand "visudo" "Install visudo and retry."

	while IFS= read -r -d '' sudoers_file; do
		deploy.validateSudoersDropIn "$sudoers_file"
		validated_any=1
	done < <(find "$sudoers_dir" -maxdepth 1 -type f -name 'lite-nas-*' -print0)

	if [ "$validated_any" -eq 1 ]; then
		log.info "Validated LiteNAS sudoers drop-ins in $sudoers_dir"
	fi
}

# Removes only the legacy main.cf selection when the containing config directory is backed up.
migrate_redundant_postfix_backup_selection() {
	local spec="$target_dir/lite-nas/backup.d/postfix.conf"
	local has_postfix_directory temporary_spec
	[ -f "$spec" ] || return 0

	has_postfix_directory="$(awk '
		/^[[:space:]]*\[/ {
			in_directory = $0 ~ /^[[:space:]]*\[directory\./
			next
		}
		in_directory && /^[[:space:]]*path=/ {
			path = $0
			sub(/^[[:space:]]*path=/, "", path)
			sub(/[[:space:]]+$/, "", path)
			if (path == "/etc/postfix") found = 1
		}
		END { print found ? 1 : 0 }
	' "$spec")" || return 1
	[ "$has_postfix_directory" = 1 ] || return 0

	temporary_spec="$(mktemp "${spec}.XXXXXX")" || return 1
	if ! awk '
		function flush() {
			if (!(section ~ /^[[:space:]]*\[file\./ && path == "/etc/postfix/main.cf")) {
				printf "%s", contents
			}
			contents = ""
			section = ""
			path = ""
		}
		{
			if ($0 ~ /^[[:space:]]*\[[^]]+\][[:space:]]*$/) {
				flush()
				section = $0
			}
			contents = contents $0 ORS
			if (section ~ /^[[:space:]]*\[file\./ && $0 ~ /^[[:space:]]*path=/) {
				path = $0
				sub(/^[[:space:]]*path=/, "", path)
				sub(/[[:space:]]+$/, "", path)
			}
		}
		END { flush() }
	' "$spec" >"$temporary_spec"; then
		rm -f -- "$temporary_spec"
		return 1
	fi
	if cmp -s -- "$spec" "$temporary_spec"; then
		rm -f -- "$temporary_spec"
		return 0
	fi
	if ! cp --attributes-only --preserve=mode,ownership,xattr -- "$spec" "$temporary_spec" ||
		! mv -f -- "$temporary_spec" "$spec"; then
		rm -f -- "$temporary_spec"
		return 1
	fi
	log.info "Removed the obsolete Postfix main.cf backup selection from $spec."
}

log.pushTask "Deploying etc configs"
# postinst reaches this entrypoint through deploy-package-runtime. Migrate
# before copying packaged configs, which would otherwise create rules.d and
# make the one-time migration skip the existing monolithic rules.json.
for rule_service in log-analysis security-automation operational-safety-automation; do
	legacy_rules="$target_dir/lite-nas/$rule_service/rules.json"
	packaged_rules="$source_dir/lite-nas/$rule_service/rules.d"
	dropin_rules="$target_dir/lite-nas/$rule_service/rules.d"
	if [ -f "$legacy_rules" ] && [ ! -d "$dropin_rules" ]; then
		case "$rule_service" in
		log-analysis)
			if ! grep -q '"rsyslog_auth"' "$legacy_rules"; then
				python3 "$SCRIPT_DIR/deploy/merge-security-action-rules.py" log-analysis "$legacy_rules" "$packaged_rules"
			fi
			;;
		security-automation)
			python3 "$SCRIPT_DIR/deploy/merge-security-action-rules.py" security-automation "$legacy_rules" "$packaged_rules"
			;;
		esac
	fi
	python3 "$SCRIPT_DIR/deploy/migrate-rule-dropins.py" \
		"$legacy_rules" "$packaged_rules" "$dropin_rules"
done
security_monitor_saved="$(mktemp -d)"
service_configs_saved="$(mktemp -d)"
backup_specs_saved="$(mktemp -d)"
before_startup_saved="$(mktemp -d)"
trap 'rm -rf "$security_monitor_saved" "$service_configs_saved" "$backup_specs_saved" "$before_startup_saved"' EXIT
# Merge before copying the tree, so a malformed local config cannot be replaced.
for config_file in "$target_dir/lite-nas/"*.conf; do
	[ -f "$config_file" ] || continue
	config_name="${config_file##*/}"
	[ -f "$source_dir/lite-nas/$config_name" ] || continue
	cp -p "$config_file" "$service_configs_saved/$config_name"
	awk -f "$SCRIPT_DIR/helpers/merge-ini-config.awk" -- \
		"$source_dir/lite-nas/$config_name" "$config_file" \
		>"$service_configs_saved/$config_name.merged"
done
if [ -d "$target_dir/lite-nas/log-analysis" ]; then
	cp -a "$target_dir/lite-nas/log-analysis" "$security_monitor_saved/log-analysis"
fi
if [ -d "$target_dir/lite-nas/security-automation" ]; then
	cp -a "$target_dir/lite-nas/security-automation" "$security_monitor_saved/security-automation"
fi
if [ -d "$target_dir/lite-nas/operational-safety-automation" ]; then
	cp -a "$target_dir/lite-nas/operational-safety-automation" "$security_monitor_saved/operational-safety-automation"
fi
if [ -d "$target_dir/lite-nas/backup.d" ]; then
	cp -a "$target_dir/lite-nas/backup.d" "$backup_specs_saved/backup.d"
fi
if [ -f "$target_dir/lite-nas/before-startup.sh" ]; then
	cp -p "$target_dir/lite-nas/before-startup.sh" "$before_startup_saved/before-startup.sh"
fi
# Migrate exact retired selections after preserving locally edited backup recipes.
# Retain the paths as optional so existing snapshots can still be read.
migrate_retired_backup_selection() {
	local spec="$1" retired="$2" temporary_spec
	shift 2
	[ -f "$spec" ] || return 0
	temporary_spec="$(mktemp "${spec}.XXXXXX")" || return 1
	if ! awk -v retired="$retired" '
		function flush(    i) {
			for (i = 1; i <= count; i++) {
				if (selected && i == optional) print "optional=true"
				else print lines[i]
			}
			if (selected && !optional) print "optional=true"
			count = selected = optional = 0
		}
		/^[[:space:]]*\[/ { flush() }
		{
			lines[++count] = $0
			key = $0
			sub(/^[[:space:]]*/, "", key)
			sub(/[[:space:]]*=[[:space:]]*/, "=", key)
			sub(/[[:space:]]*$/, "", key)
			if (key == "path=" retired) selected = 1
			if (key ~ /^optional=/) optional = count
		}
		END { flush() }
	' "$spec" >"$temporary_spec"; then
		rm -f -- "$temporary_spec"
		return 1
	fi
	local section path
	while [ "$#" -gt 0 ]; do
		section="$1" path="$2"
		shift 2
		if awk -F= -v path="$path" '
			/^[[:space:]]*path[[:space:]]*=/ {
				value = $2
				gsub(/^[[:space:]]+|[[:space:]]+$/, "", value)
				if (value == path) found = 1
			}
			END { exit !found }
		' "$temporary_spec"; then
			continue
		fi
		while grep -Fxq "[file.$section]" "$temporary_spec"; do
			section="$section-current"
		done
		printf '\n[file.%s]\npath=%s\noptional=true\n' "$section" "$path" >>"$temporary_spec" || return 1
	done
	if cmp -s -- "$spec" "$temporary_spec"; then
		rm -f -- "$temporary_spec"
		return
	fi
	if ! cp --attributes-only --preserve=mode,ownership,xattr -- "$spec" "$temporary_spec" ||
		! mv -f -- "$temporary_spec" "$spec"; then
		rm -f -- "$temporary_spec"
		return 1
	fi
}

old_moments_link=/usr/share/lite-nas/nginx/moments.conf
if [ "$target_dir" = "/etc" ] && [ -L "$old_moments_link" ] && [ "$(readlink "$old_moments_link")" = "/usr/share/lite-nas/moments/nginx/moments.conf" ]; then
	rm -f "$old_moments_link"
fi
config_entries=("$source_dir"/*)
for config_entry in "${config_entries[@]}"; do
	[ -e "$config_entry" ] || [ -L "$config_entry" ] || continue
	config_name="${config_entry##*/}"
	if [ "$manage_nats_config" -eq 0 ] && { [ "$config_name" = "nats-server.conf" ] || [ "$config_name" = "nats-server" ]; }; then
		continue
	fi
	# Postfix has a dedicated deploy helper that seeds missing defaults and
	# preserves host-managed main.cf, master.cf, and relay configuration.
	if [ "$config_name" = "postfix" ]; then
		continue
	fi
	cp -a "$config_entry" "$target_dir/"
done
for original_config in "$service_configs_saved/"*.conf; do
	[ -f "$original_config" ] || continue
	config_name="${original_config##*/}"
	cp -p "$original_config" "$target_dir/lite-nas/$config_name"
	cat "$service_configs_saved/$config_name.merged" >"$target_dir/lite-nas/$config_name"
done
if [ -d "$security_monitor_saved/log-analysis" ]; then
	cp -a "$security_monitor_saved/log-analysis" "$target_dir/lite-nas/"
fi
if [ -d "$security_monitor_saved/security-automation" ]; then
	cp -a "$security_monitor_saved/security-automation" "$target_dir/lite-nas/"
fi
if [ -d "$security_monitor_saved/operational-safety-automation" ]; then
	cp -a "$security_monitor_saved/operational-safety-automation" "$target_dir/lite-nas/"
fi
if [ -d "$backup_specs_saved/backup.d" ]; then
	cp -a "$backup_specs_saved/backup.d" "$target_dir/lite-nas/"
fi
for rule_service in log-analysis security-automation; do
	python3 "$SCRIPT_DIR/deploy/migrate-rule-dropins.py" --repair-rule-drift \
		"$source_dir/lite-nas/$rule_service/rules.d" "$target_dir/lite-nas/$rule_service/rules.d"
done
migrate_redundant_postfix_backup_selection
migrate_retired_backup_selection "$target_dir/lite-nas/backup.d/apparmor.conf" \
	/etc/apparmor.d/usr.libexec.lite-nas.antivirus \
	antivirus-container /etc/apparmor.d/usr.libexec.lite-nas.antivirus-container \
	antivirus-updater /etc/apparmor.d/usr.libexec.lite-nas.antivirus-updater
migrate_retired_backup_selection "$target_dir/lite-nas/backup.d/apparmor.conf" \
	/etc/apparmor.d/usr.libexec.lite-nas.auth-service \
	auth-container /etc/apparmor.d/usr.libexec.lite-nas.auth-container
migrate_retired_backup_selection "$target_dir/lite-nas/backup.d/apparmor.conf" \
	/etc/apparmor.d/usr.libexec.lite-nas.journal-manager \
	journal-manager /etc/apparmor.d/lite-nas-journal-manager
migrate_retired_backup_selection "$target_dir/lite-nas/backup.d/apparmor.conf" \
	/etc/apparmor.d/usr.libexec.lite-nas.operational-safety-automation \
	security-automation-container /etc/apparmor.d/lite-nas-security-automation \
	security-automation-effect /etc/apparmor.d/lite-nas-security-automation-effect \
	operational-safety-automation-container /etc/apparmor.d/lite-nas-operational-safety-automation \
	operational-safety-automation-effect /etc/apparmor.d/lite-nas-operational-safety-automation-effect
migrate_retired_backup_selection "$target_dir/lite-nas/backup.d/systemd.conf" \
	/etc/systemd/system/lite-nas-log-analysis.socket
# The retired Tailscale CLI plugin spec may survive as a dpkg conffile and is
# also copied from the saved local backup.d tree above. Remove it after all
# config copies so package upgrades and later deployments cannot restore it.
rm -f -- "$target_dir/lite-nas/backup.d/tailscale.conf"
if [ -f "$before_startup_saved/before-startup.sh" ]; then
	cp -p "$before_startup_saved/before-startup.sh" "$target_dir/lite-nas/before-startup.sh"
fi
log.popTask

# visudo checks the live sudoers include directory ownership during validation.
deploy.normalizeEtcPermissions "$target_dir"

if [ "$target_dir" = /etc ]; then
	deploy.refreshDockerAideRules
fi

validate_sudoers_drop_ins "$target_dir/sudoers.d"

if [ "$restart_services" -eq 1 ]; then
	deploy.restartAffectedServices
else
	log.info "Skipping affected service restart."
fi

log.info "Config deployment completed."
