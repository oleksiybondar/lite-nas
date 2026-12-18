#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

deploy.systemdManagementServices.requireTools() {
	local tool
	for tool in apparmor_parser awk getent grep groupadd id install mv systemctl useradd usermod rsyslogd; do
		log.requireCommand "$tool" "Install Docker, AppArmor, and account-management tooling." || return 1
	done
	deploy.containerizedGoService.requireTools
}

deploy.systemdManagementServices.ensureGroup() {
	if ! getent group "$1" >/dev/null 2>&1; then
		groupadd --system "$1"
	fi
}

# Remove the obsolete socket-activated Python control helper during upgrade.
deploy.systemdManagementServices.removeLegacyUnitFileControl() {
	local profile_file=/etc/apparmor.d/lite-nas-systemd-unit-file-control
	local loaded_profiles=/sys/kernel/security/apparmor/profiles
	local socket_unit=lite-nas-systemd-unit-file-control.socket
	local instance_units instance_line instance_unit
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" = 1 ]; then
		return 0
	fi
	if deploy.hasUsableSystemd; then
		if systemctl cat "$socket_unit" >/dev/null 2>&1; then
			if systemctl is-active --quiet "$socket_unit"; then
				systemctl stop "$socket_unit" || return 1
			fi
			if systemctl is-enabled --quiet "$socket_unit"; then
				systemctl disable "$socket_unit" || return 1
			fi
			instance_units="$(systemctl list-units --all --type=service --plain --no-legend --no-pager \
				'lite-nas-systemd-unit-file-control@*.service')" || return 1
			while IFS= read -r instance_line; do
				instance_unit="${instance_line%%[[:space:]]*}"
				if [[ "$instance_unit" =~ ^lite-nas-systemd-unit-file-control@[A-Za-z0-9_.:@-]+\.service$ ]]; then
					systemctl stop -- "$instance_unit" || return 1
				fi
			done <<<"$instance_units"
		fi
	fi
	if [ -r "$loaded_profiles" ] && grep -Fq "lite-nas-systemd-unit-file-control " "$loaded_profiles"; then
		if [ -f "$profile_file" ] && [ ! -L "$profile_file" ]; then
			apparmor_parser -R "$profile_file" || return 1
		else
			log.error "Cannot unload the legacy AppArmor profile without its regular profile file."
			return 1
		fi
	fi
	deploy.containerizedGoService.removeHostFile "$profile_file" || return 1
	deploy.containerizedGoService.removeHostFile /etc/systemd/system/lite-nas-systemd-unit-file-control.socket || return 1
	deploy.containerizedGoService.removeHostFile /etc/systemd/system/lite-nas-systemd-unit-file-control@.service || return 1
	deploy.containerizedGoService.removeHostFile /usr/libexec/lite-nas/systemd-unit-file-control.py || return 1
	if [ -S /run/lite-nas-systemd-unit-file-control.sock ]; then
		rm -f -- /run/lite-nas-systemd-unit-file-control.sock || return 1
	elif [ -e /run/lite-nas-systemd-unit-file-control.sock ]; then
		log.error "Refusing to remove a non-socket legacy control path."
		return 1
	fi
	if deploy.hasUsableSystemd; then
		systemctl daemon-reload || return 1
	fi
}

# Install a writable policy directory owned by Services Manager and readable by Watchdog.
deploy.systemdManagementServices.initializeWatchdogPolicy() {
	local policy_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/service-watchdog-policy.conf"
	local policy_dir=/etc/lite-nas/service-watchdog-policy
	local policy_file="$policy_dir/targets.conf"
	local legacy_config=/etc/lite-nas/service-watchdog.conf
	local temporary
	local manager_user=lite-nas-services-manager

	if [ ! -f "$policy_source" ]; then
		log.error "Missing packaged Watchdog policy: $policy_source"
		return 1
	fi
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" = 1 ]; then
		return 0
	fi
	if ! id "$manager_user" >/dev/null 2>&1; then
		log.error "Install Services Manager before creating its Watchdog policy directory."
		return 1
	fi
	if [ -L "$policy_dir" ] || { [ -e "$policy_dir" ] && [ ! -d "$policy_dir" ]; }; then
		log.error "Refusing to use a non-directory Watchdog policy path: $policy_dir"
		return 1
	fi
	install -d -m 2750 -o "$manager_user" -g lite-nas "$policy_dir" || return 1
	if [ -L "$policy_file" ] || { [ -e "$policy_file" ] && [ ! -f "$policy_file" ]; }; then
		log.error "Refusing to replace a non-regular Watchdog policy: $policy_file"
		return 1
	fi
	if [ ! -e "$policy_file" ]; then
		temporary="$(mktemp "$policy_dir/.targets.conf.XXXXXX")" || return 1
		if [ -L "$legacy_config" ]; then
			rm -f -- "$temporary"
			log.error "Refusing to read a symlinked legacy Watchdog config."
			return 1
		elif [ -e "$legacy_config" ] && [ ! -f "$legacy_config" ]; then
			rm -f -- "$temporary"
			log.error "Refusing to read a non-regular legacy Watchdog config."
			return 1
		elif [ -f "$legacy_config" ]; then
			awk '
				/^[[:space:]]*\[[^][]+\][[:space:]]*$/ {
					section = $0
					sub(/^[[:space:]]*\[/, "", section)
					sub(/\][[:space:]]*$/, "", section)
					sub(/^[[:space:]]+/, "", section)
					sub(/[[:space:]]+$/, "", section)
					keep = section == "watchdog" || section ~ /^unit\./
				}
				keep { print }
			' "$legacy_config" >"$temporary" || {
				rm -f -- "$temporary"
				return 1
			}
			if ! grep -Eq '^[[:space:]]*\[[[:space:]]*watchdog[[:space:]]*\][[:space:]]*$' "$temporary" ||
				! grep -Eq '^[[:space:]]*units[[:space:]]*=' "$temporary"; then
				rm -f -- "$temporary"
				install -m 0640 -o "$manager_user" -g lite-nas "$policy_source" "$temporary" || return 1
			fi
		else
			install -m 0640 -o "$manager_user" -g lite-nas "$policy_source" "$temporary" || return 1
		fi
		if ! chown "$manager_user:lite-nas" "$temporary" || ! chmod 0640 "$temporary"; then
			rm -f -- "$temporary"
			return 1
		fi
		mv -f -- "$temporary" "$policy_file" || {
			rm -f -- "$temporary"
			return 1
		}
	fi
	chown "$manager_user:lite-nas" "$policy_file" && chmod 0640 "$policy_file" || return 1
}

# Install the packaged host Polkit policy.
deploy.systemdManagementServices.installPolkitRules() {
	local rules_source="$LITE_NAS_REPO_ROOT/configs/etc/polkit-1/rules.d/60-lite-nas-systemd-control.rules"

	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" = 1 ]; then
		return 0
	fi
	if [ ! -f "$rules_source" ]; then
		log.error "Missing packaged systemd Polkit policy: $rules_source"
		return 1
	fi
	install -D -o root -g root -m 0644 "$rules_source" \
		/etc/polkit-1/rules.d/60-lite-nas-systemd-control.rules
}

# Deploy a host monitoring or system-management container and retire its host policy files.
deploy.systemdManagementServices.deploy() {
	local name="$1" source_binary="$2" should_start="${3:-1}"
	local user="lite-nas-$name"
	local image
	image="lite-nas/$name:$(packageVersion.serviceImageTag)" || return 1
	local archive config_source unit_source profile profile_file legacy_profile legacy_profile_name
	local log_file env_file env_prefix rule_source legacy_sudoers supplementary_group_list access_group
	local legacy_log_file=""
	local -a supplementary_groups=()

	case "$name" in
	mount-monitor)
		archive="${LITE_NAS_MOUNT_MONITOR_IMAGE_ARCHIVE:-}"
		profile=lite-nas-mount-monitor-container
		legacy_profile=/etc/apparmor.d/usr.libexec.lite-nas.mount-monitor
		legacy_profile_name=/usr/libexec/lite-nas/mount-monitor
		supplementary_groups=(lite-nas)
		;;
	service-metrics)
		archive="${LITE_NAS_SERVICE_METRICS_IMAGE_ARCHIVE:-}"
		legacy_log_file=/var/lib/lite-nas/service-metrics.log
		profile=lite-nas-service-metrics-container
		legacy_profile=/etc/apparmor.d/usr.libexec.lite-nas.service-metrics
		legacy_profile_name=/usr/libexec/lite-nas/service-metrics
		supplementary_groups=(lite-nas)
		;;
	session-manager)
		archive="${LITE_NAS_SESSION_MANAGER_IMAGE_ARCHIVE:-}"
		profile=lite-nas-session-manager-container
		legacy_profile=/etc/apparmor.d/usr.libexec.lite-nas.session-manager
		legacy_profile_name=/usr/libexec/lite-nas/session-manager
		supplementary_groups=(lite-nas)
		;;
	system-service-monitor)
		archive="${LITE_NAS_SYSTEM_SERVICE_MONITOR_IMAGE_ARCHIVE:-}"
		profile=lite-nas-system-service-monitor-container
		legacy_profile=/etc/apparmor.d/usr.libexec.lite-nas.system-service-monitor
		legacy_profile_name=/usr/libexec/lite-nas/system-service-monitor
		supplementary_groups=(lite-nas lite-nas-operator)
		;;
	service-watchdog)
		archive="${LITE_NAS_SERVICE_WATCHDOG_IMAGE_ARCHIVE:-}"
		profile=lite-nas-service-watchdog-container
		legacy_profile=/etc/apparmor.d/usr.libexec.lite-nas.service-watchdog
		legacy_profile_name=/usr/libexec/lite-nas/service-watchdog
		supplementary_groups=(lite-nas lite-nas-security)
		;;
	services-manager)
		archive="${LITE_NAS_SERVICES_MANAGER_IMAGE_ARCHIVE:-}"
		profile=lite-nas-services-manager-container
		legacy_profile=/etc/apparmor.d/usr.libexec.lite-nas.services-manager
		legacy_profile_name=/usr/libexec/lite-nas/services-manager
		supplementary_groups=(lite-nas)
		;;
	*)
		log.error "Unknown containerized system-management service: $name"
		return 2
		;;
	esac

	config_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/$name.conf"
	unit_source="$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/$user.service"
	profile_file="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/$profile"
	rule_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/$name.json"
	log_file="/var/log/lite-nas/$name.log"
	env_file="/etc/lite-nas/$name.env"
	env_prefix="$(printf '%s' "$name" | tr '[:lower:]-' '[:upper:]_')"
	legacy_sudoers="/etc/sudoers.d/$user"

	deploy.systemdManagementServices.requireTools || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] && [ -z "$archive" ] && [ ! -f "$source_binary" ]; then
		log.error "Missing $name binary or image archive."
		return 1
	fi
	if [ ! -f "$config_source" ] || [ ! -f "$unit_source" ] ||
		[ ! -f "$profile_file" ] || [ ! -f "$rule_source" ]; then
		log.error "Missing configuration, unit, container profile, or Log Analysis rule for $name."
		return 1
	fi

	if deploy.hasUsableSystemd; then
		if systemctl cat "$user.service" >/dev/null 2>&1; then
			systemctl stop "$user.service" || return 1
		fi
	fi
	if [ "$name" = "service-watchdog" ] && [ -L /etc/lite-nas/service-watchdog.conf ]; then
		log.error "Refusing to merge a symlinked Watchdog configuration."
		return 1
	fi
	deploy.containerizedGoService.removeLegacyProfile "$legacy_profile" "$legacy_profile_name" || return 1
	if [ "$name" != "mount-monitor" ]; then
		deploy.containerizedGoService.removeHostFile "$legacy_sudoers" || return 1
	fi
	if [ "$name" = "services-manager" ]; then
		deploy.systemdManagementServices.removeLegacyUnitFileControl || return 1
	fi

	deploy.systemdManagementServices.ensureGroup "$user" || return 1
	for access_group in "${supplementary_groups[@]}"; do
		deploy.systemdManagementServices.ensureGroup "$access_group" || return 1
	done
	supplementary_group_list="$(
		IFS=,
		printf '%s' "${supplementary_groups[*]}"
	)"
	if ! id "$user" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin \
			--gid "$user" --groups "$supplementary_group_list" "$user" || return 1
	else
		usermod --gid "$user" --append --groups "$supplementary_group_list" "$user" || return 1
	fi

	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing --user "$user" || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-auth-token-certificates.sh" --if-missing || return 1
	install -d -m 0711 -o root -g lite-nas /etc/lite-nas || return 1
	deploy.installMergedConfig "$config_source" "/etc/lite-nas/$name.conf" "$user" lite-nas || return 1
	case "$name" in
	session-manager)
		local prior_nats_url=tls://127.0.0.1:4222
		if grep -Fxq 'url=tls://lite-nas-nats-operational:4222' "/etc/lite-nas/$name.conf"; then
			prior_nats_url=tls://lite-nas-nats-operational:4222
		fi
		deploy.containerizedGoService.setConfigValue "/etc/lite-nas/$name.conf" messaging url \
			tls://lite-nas-nats-security:4222 "$prior_nats_url" || return 1
		;;
	mount-monitor | system-service-monitor | service-watchdog)
		deploy.containerizedGoService.setConfigValue "/etc/lite-nas/$name.conf" messaging url \
			tls://lite-nas-nats-security:4222 tls://127.0.0.1:4222 || return 1
		;;
	service-metrics | services-manager)
		deploy.containerizedGoService.setConfigValue "/etc/lite-nas/$name.conf" messaging url \
			tls://lite-nas-nats-operational:4222 tls://127.0.0.1:4222 || return 1
		;;
	esac
	if [ "$name" = "service-watchdog" ] || [ "$name" = "services-manager" ]; then
		deploy.systemdManagementServices.initializeWatchdogPolicy || return 1
	fi
	case "$name" in
	session-manager)
		install -D -o root -g root -m 0644 \
			"$LITE_NAS_REPO_ROOT/configs/etc/polkit-1/rules.d/60-lite-nas-session-control.rules" \
			"/etc/polkit-1/rules.d/60-lite-nas-session-control.rules" || return 1
		;;
	service-watchdog | services-manager)
		deploy.systemdManagementServices.installPolkitRules || return 1
		;;
	esac
	deploy.containerizedGoService.setConfigValue "/etc/lite-nas/$name.conf" logging file_path \
		"/var/log/$name.log" "$log_file" || return 1
	deploy.containerizedGoService.prepareLogTarget "$user" "$user" /var/log/lite-nas "$log_file" "$legacy_log_file" || return 1
	deploy.containerizedGoService.installEnvironment \
		"$user" "$user" "$env_file" "$env_prefix" "$image" "${supplementary_groups[@]}" || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$image" \
		"$LITE_NAS_REPO_ROOT/docker/$name/Dockerfile" "$name" "$archive" || return 1
	deploy.containerizedGoService.installProfile "$profile" || return 1
	deploy.containerizedGoService.removeHostBinary "/usr/libexec/lite-nas/$name" || return 1
	case "$name" in
	system-service-monitor | service-metrics | services-manager | session-manager | mount-monitor | service-watchdog)
		deploy.containerizedGoService.installResourceSlice "$name" /etc/systemd/system || return 1
		;;
	esac
	install -D -m 0644 "$unit_source" "/etc/systemd/system/$user.service" || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn "$rule_source" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
		deploy.enableAndRefreshService "$user.service" || return 1
	fi
}
