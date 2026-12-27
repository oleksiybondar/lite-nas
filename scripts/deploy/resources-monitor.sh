#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly LITE_NAS_RESOURCES_MONITOR_SERVICE_NAME="${LITE_NAS_RESOURCES_MONITOR_SERVICE_NAME:-lite-nas-resources-monitor}"
readonly LITE_NAS_RESOURCES_MONITOR_RUNTIME_USER="${LITE_NAS_RESOURCES_MONITOR_RUNTIME_USER:-lite-nas-resources-monitor}"
readonly LITE_NAS_RESOURCES_MONITOR_RUNTIME_GROUP="${LITE_NAS_RESOURCES_MONITOR_RUNTIME_GROUP:-$LITE_NAS_RESOURCES_MONITOR_RUNTIME_USER}"
readonly LITE_NAS_RESOURCES_MONITOR_CONFIG_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly LITE_NAS_RESOURCES_MONITOR_OPERATOR_GROUP="${LITE_NAS_OPERATOR_GROUP:-lite-nas-operator}"
readonly LITE_NAS_RESOURCES_MONITOR_BINARY_TARGET="${LITE_NAS_RESOURCES_MONITOR_BINARY_TARGET:-/usr/libexec/lite-nas/resources-monitor}"
readonly LITE_NAS_RESOURCES_MONITOR_ENV_FILE="${LITE_NAS_RESOURCES_MONITOR_ENV_FILE:-/etc/lite-nas/resources-monitor.env}"
readonly LITE_NAS_RESOURCES_MONITOR_IMAGE="${LITE_NAS_RESOURCES_MONITOR_IMAGE:-lite-nas/resources-monitor:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_RESOURCES_MONITOR_CONFIG_DIR="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
readonly LITE_NAS_RESOURCES_MONITOR_CONFIG_SOURCE="${LITE_NAS_RESOURCES_MONITOR_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/resources-monitor.conf}"
readonly LITE_NAS_RESOURCES_MONITOR_CONFIG_TARGET="${LITE_NAS_RESOURCES_MONITOR_CONFIG_TARGET:-$LITE_NAS_RESOURCES_MONITOR_CONFIG_DIR/resources-monitor.conf}"
readonly LITE_NAS_RESOURCES_MONITOR_RULES_SOURCE_DIR="${LITE_NAS_RESOURCES_MONITOR_RULES_SOURCE_DIR:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/resources-monitor/rules}"
readonly LITE_NAS_RESOURCES_MONITOR_RULES_TARGET_DIR="${LITE_NAS_RESOURCES_MONITOR_RULES_TARGET_DIR:-$LITE_NAS_RESOURCES_MONITOR_CONFIG_DIR/resources-monitor/rules}"
readonly LITE_NAS_RESOURCES_MONITOR_UNIT_TEMPLATE="${LITE_NAS_RESOURCES_MONITOR_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-resources-monitor.service}"
readonly LITE_NAS_RESOURCES_MONITOR_UNIT_TARGET="${LITE_NAS_RESOURCES_MONITOR_UNIT_TARGET:-/etc/systemd/system/lite-nas-resources-monitor.service}"
readonly LITE_NAS_RESOURCES_MONITOR_LOG_DIR="${LITE_NAS_RESOURCES_MONITOR_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_RESOURCES_MONITOR_LOG_FILE="${LITE_NAS_RESOURCES_MONITOR_LOG_FILE:-$LITE_NAS_RESOURCES_MONITOR_LOG_DIR/resources-monitor.log}"

deploy.resourcesMonitor.requireTools() {
	deploy.containerizedGoService.requireTools || return 1
	local tool
	local tools=(getent groupadd install chmod chown cp find id useradd usermod systemctl realpath)
	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required system tooling and retry."
	done
}

deploy.resourcesMonitor.ensureGroup() {
	local group_name="$1"
	if getent group "$group_name" >/dev/null 2>&1; then
		return 0
	fi
	groupadd --system "$group_name"
}

deploy.resourcesMonitor.ensureRuntimeUser() {
	deploy.resourcesMonitor.ensureGroup "$LITE_NAS_RESOURCES_MONITOR_CONFIG_GROUP"
	deploy.resourcesMonitor.ensureGroup "$LITE_NAS_RESOURCES_MONITOR_RUNTIME_GROUP"
	deploy.resourcesMonitor.ensureGroup "$LITE_NAS_RESOURCES_MONITOR_OPERATOR_GROUP"
	if ! id "$LITE_NAS_RESOURCES_MONITOR_RUNTIME_USER" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin \
			--gid "$LITE_NAS_RESOURCES_MONITOR_RUNTIME_GROUP" \
			--groups "$LITE_NAS_RESOURCES_MONITOR_CONFIG_GROUP,$LITE_NAS_RESOURCES_MONITOR_OPERATOR_GROUP" \
			"$LITE_NAS_RESOURCES_MONITOR_RUNTIME_USER"
		return 0
	fi

	usermod \
		--gid "$LITE_NAS_RESOURCES_MONITOR_RUNTIME_GROUP" \
		--append \
		--groups "$LITE_NAS_RESOURCES_MONITOR_CONFIG_GROUP,$LITE_NAS_RESOURCES_MONITOR_OPERATOR_GROUP" \
		"$LITE_NAS_RESOURCES_MONITOR_RUNTIME_USER"
}

deploy.resourcesMonitor.installConfig() {
	if [ ! -f "$LITE_NAS_RESOURCES_MONITOR_CONFIG_SOURCE" ]; then
		log.error "Missing resources-monitor config source: $LITE_NAS_RESOURCES_MONITOR_CONFIG_SOURCE"
		exit 1
	fi

	install -d -m 0711 -o root -g "$LITE_NAS_RESOURCES_MONITOR_CONFIG_GROUP" "$LITE_NAS_RESOURCES_MONITOR_CONFIG_DIR"
	deploy.installMergedConfig "$LITE_NAS_RESOURCES_MONITOR_CONFIG_SOURCE" "$LITE_NAS_RESOURCES_MONITOR_CONFIG_TARGET" "$LITE_NAS_RESOURCES_MONITOR_RUNTIME_USER" "$LITE_NAS_RESOURCES_MONITOR_CONFIG_GROUP" || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_RESOURCES_MONITOR_CONFIG_TARGET" messaging url \
		tls://lite-nas-nats-operational:4222 tls://127.0.0.1:4222 || return 1
	# Replace only the former packaged file list; keep custom lists intact.
	local previous_files='files=/etc/lite-nas/resources-monitor/rules/system-metrics.json,/etc/lite-nas/resources-monitor/rules/network-metrics.json,/etc/lite-nas/resources-monitor/rules/disk-metrics.json,/etc/lite-nas/resources-monitor/rules/zfs-metrics.json,/etc/lite-nas/resources-monitor/rules/sensor-monitor.json'
	if grep -Fxq "$previous_files" "$LITE_NAS_RESOURCES_MONITOR_CONFIG_TARGET"; then
		sed -i "s@^$previous_files\$@files=/etc/lite-nas/resources-monitor/rules@" "$LITE_NAS_RESOURCES_MONITOR_CONFIG_TARGET"
	fi
}

deploy.resourcesMonitor.installRules() {
	local rules_file
	local rules_parent_dir

	if [ ! -d "$LITE_NAS_RESOURCES_MONITOR_RULES_SOURCE_DIR" ]; then
		log.error "Missing resources-monitor rules source directory: $LITE_NAS_RESOURCES_MONITOR_RULES_SOURCE_DIR"
		exit 1
	fi

	rules_parent_dir="$(dirname "$LITE_NAS_RESOURCES_MONITOR_RULES_TARGET_DIR")"
	install -d -m 0750 -o "$LITE_NAS_RESOURCES_MONITOR_RUNTIME_USER" -g "$LITE_NAS_RESOURCES_MONITOR_CONFIG_GROUP" "$rules_parent_dir"
	install -d -m 0750 -o "$LITE_NAS_RESOURCES_MONITOR_RUNTIME_USER" -g "$LITE_NAS_RESOURCES_MONITOR_CONFIG_GROUP" "$LITE_NAS_RESOURCES_MONITOR_RULES_TARGET_DIR"

	while IFS= read -r -d '' rules_file; do
		if [ ! -e "$LITE_NAS_RESOURCES_MONITOR_RULES_TARGET_DIR/$(basename "$rules_file")" ]; then
			install -m 0640 -o "$LITE_NAS_RESOURCES_MONITOR_RUNTIME_USER" -g "$LITE_NAS_RESOURCES_MONITOR_CONFIG_GROUP" \
				"$rules_file" \
				"$LITE_NAS_RESOURCES_MONITOR_RULES_TARGET_DIR/$(basename "$rules_file")"
		fi
	done < <(find "$LITE_NAS_RESOURCES_MONITOR_RULES_SOURCE_DIR" -maxdepth 1 -type f -name '*.json' -print0)
}

deploy.resourcesMonitor.installLogTarget() {
	deploy.containerizedGoService.prepareLogTarget \
		"$LITE_NAS_RESOURCES_MONITOR_RUNTIME_USER" "$LITE_NAS_RESOURCES_MONITOR_RUNTIME_GROUP" \
		"$LITE_NAS_RESOURCES_MONITOR_LOG_DIR" "$LITE_NAS_RESOURCES_MONITOR_LOG_FILE"
}

deploy.resourcesMonitor.installUnitFile() {
	if [ ! -f "$LITE_NAS_RESOURCES_MONITOR_UNIT_TEMPLATE" ]; then
		log.error "Missing resources-monitor systemd unit template: $LITE_NAS_RESOURCES_MONITOR_UNIT_TEMPLATE"
		exit 1
	fi
	deploy.containerizedGoService.installResourceSlice resources-monitor "${LITE_NAS_RESOURCES_MONITOR_UNIT_TARGET%/*}" || return 1
	install -D -m 0644 "$LITE_NAS_RESOURCES_MONITOR_UNIT_TEMPLATE" "$LITE_NAS_RESOURCES_MONITOR_UNIT_TARGET"
}

deploy.resourcesMonitor.enableAndStart() {
	deploy.enableAndRefreshService "$LITE_NAS_RESOURCES_MONITOR_SERVICE_NAME.service"
}

deploy.resourcesMonitor.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_RESOURCES_MONITOR_IMAGE_ARCHIVE:-}}"
	local legacy_profile="/etc/apparmor.d/usr.libexec.lite-nas.resources-monitor"
	local unit="$LITE_NAS_RESOURCES_MONITOR_SERVICE_NAME.service"

	deploy.containerizedGoService.requireTools || return 1
	deploy.resourcesMonitor.ensureRuntimeUser || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$LITE_NAS_RESOURCES_MONITOR_IMAGE" \
		"$LITE_NAS_REPO_ROOT/docker/resources-monitor/Dockerfile" resources-monitor "$image_archive" || return 1
	deploy.containerizedGoService.installProfile usr.libexec.lite-nas.resources-monitor-container || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] &&
		{ [ -e "$legacy_profile" ] || [ -e "$LITE_NAS_RESOURCES_MONITOR_BINARY_TARGET" ]; } &&
		deploy.hasUsableSystemd && systemctl is-active --quiet "$unit"; then
		systemctl stop "$unit" || return 1
	fi
	deploy.resourcesMonitor.installConfig || return 1
	deploy.resourcesMonitor.installRules || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_RESOURCES_MONITOR_CONFIG_TARGET" \
		logging file_path /var/log/resources-monitor.log /var/log/lite-nas/resources-monitor.log || return 1
	deploy.resourcesMonitor.installLogTarget || return 1
	deploy.containerizedGoService.installEnvironment \
		"$LITE_NAS_RESOURCES_MONITOR_RUNTIME_USER" "$LITE_NAS_RESOURCES_MONITOR_RUNTIME_GROUP" \
		"$LITE_NAS_RESOURCES_MONITOR_ENV_FILE" RESOURCES_MONITOR "$LITE_NAS_RESOURCES_MONITOR_IMAGE" \
		"$LITE_NAS_RESOURCES_MONITOR_CONFIG_GROUP" || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn \
		"$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/resources-monitor.json" || return 1
	deploy.resourcesMonitor.installUnitFile || return 1
	deploy.containerizedGoService.removeLegacyProfile "$legacy_profile" /usr/libexec/lite-nas/resources-monitor || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_RESOURCES_MONITOR_BINARY_TARGET" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
		deploy.resourcesMonitor.enableAndStart || return 1
		return 0
	fi

	log.info "Skipping resources-monitor enable/start."
}
