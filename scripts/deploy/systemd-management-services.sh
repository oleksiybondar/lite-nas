#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

deploy.systemdManagementServices.requireTools() {
	local tool
	for tool in apparmor_parser getent groupadd id install python3 systemctl useradd usermod rsyslogd; do
		log.requireCommand "$tool" "Install Docker, AppArmor, and account-management tooling." || return 1
	done
	deploy.containerizedGoService.requireTools
}

deploy.systemdManagementServices.ensureGroup() {
	if ! getent group "$1" >/dev/null 2>&1; then
		groupadd --system "$1"
	fi
}

# Install and activate the narrow host helper required for enable/disable.
deploy.systemdManagementServices.installUnitFileControl() {
	local should_start="${1:-1}"
	local helper_source="$LITE_NAS_REPO_ROOT/scripts/helpers/systemd-unit-file-control.py"
	local socket_source="$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-systemd-unit-file-control.socket"
	local service_source="$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-systemd-unit-file-control@.service"
	local profile_source="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/lite-nas-systemd-unit-file-control"
	local profile_target=/etc/apparmor.d/lite-nas-systemd-unit-file-control
	local source

	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" = 1 ]; then
		return 0
	fi
	for source in "$helper_source" "$socket_source" "$service_source" "$profile_source"; do
		if [ ! -f "$source" ]; then
			log.error "Missing host unit-file control component: $source"
			return 1
		fi
	done
	install -D -o root -g root -m 0755 "$helper_source" /usr/libexec/lite-nas/systemd-unit-file-control.py || return 1
	install -D -o root -g root -m 0644 "$socket_source" /etc/systemd/system/lite-nas-systemd-unit-file-control.socket || return 1
	install -D -o root -g root -m 0644 "$service_source" /etc/systemd/system/lite-nas-systemd-unit-file-control@.service || return 1
	install -D -o root -g root -m 0644 "$profile_source" "$profile_target" || return 1
	apparmor_parser -r -I /etc/apparmor.d "$profile_target" || return 1

	if deploy.hasUsableSystemd; then
		systemctl daemon-reload || return 1
		if [ "$should_start" = "1" ]; then
			systemctl enable --now lite-nas-systemd-unit-file-control.socket || return 1
		fi
	else
		log.warn "Systemd is unavailable; the unit-file control socket was not activated."
	fi
}

# Install the packaged, narrowly scoped host Polkit policy.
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

# Deploy one systemd client container and remove its legacy host policy files.
deploy.systemdManagementServices.deploy() {
	local name="$1" source_binary="$2" should_start="${3:-1}"
	local user="lite-nas-$name"
	local image="lite-nas/$name:local"
	local archive config_source unit_source profile profile_file legacy_profile legacy_profile_name
	local log_file env_file env_prefix rule_source legacy_sudoers supplementary_group_list access_group
	local -a supplementary_groups=()

	case "$name" in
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
	deploy.containerizedGoService.removeLegacyProfile "$legacy_profile" "$legacy_profile_name" || return 1
	deploy.containerizedGoService.removeHostFile "$legacy_sudoers" || return 1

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
	service-watchdog | services-manager)
		deploy.systemdManagementServices.installPolkitRules || return 1
		;;
	esac
	deploy.containerizedGoService.setConfigValue "/etc/lite-nas/$name.conf" logging file_path \
		"/var/log/$name.log" "$log_file" || return 1
	deploy.containerizedGoService.prepareLogTarget "$user" "$user" /var/log/lite-nas "$log_file" || return 1
	deploy.containerizedGoService.installEnvironment \
		"$user" "$user" "$env_file" "$env_prefix" "$image" "${supplementary_groups[@]}" || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$image" \
		"$LITE_NAS_REPO_ROOT/docker/$name/Dockerfile" "$name" "$archive" || return 1
	deploy.containerizedGoService.installProfile "$profile" || return 1
	if [ "$name" = "services-manager" ]; then
		deploy.systemdManagementServices.installUnitFileControl "$should_start" || return 1
	fi
	deploy.containerizedGoService.removeHostBinary "/usr/libexec/lite-nas/$name" || return 1
	install -D -m 0644 "$unit_source" "/etc/systemd/system/$user.service" || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn "$rule_source" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
		deploy.enableAndRefreshService "$user.service" || return 1
	fi
}
