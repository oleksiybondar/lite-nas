#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly LITE_NAS_SENSOR_MONITOR_SERVICE_NAME="${LITE_NAS_SENSOR_MONITOR_SERVICE_NAME:-lite-nas-sensor-monitor}"
readonly LITE_NAS_SENSOR_MONITOR_RUNTIME_USER="${LITE_NAS_SENSOR_MONITOR_RUNTIME_USER:-lite-nas-sensor-monitor}"
readonly LITE_NAS_SENSOR_MONITOR_RUNTIME_GROUP="${LITE_NAS_SENSOR_MONITOR_RUNTIME_GROUP:-$LITE_NAS_SENSOR_MONITOR_RUNTIME_USER}"
readonly LITE_NAS_SENSOR_MONITOR_CONFIG_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly LITE_NAS_SENSOR_MONITOR_BINARY_TARGET="${LITE_NAS_SENSOR_MONITOR_BINARY_TARGET:-/usr/libexec/lite-nas/sensor-monitor}"
readonly LITE_NAS_SENSOR_MONITOR_CONFIG_DIR="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
readonly LITE_NAS_SENSOR_MONITOR_CONFIG_SOURCE="${LITE_NAS_SENSOR_MONITOR_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/sensor-monitor.conf}"
readonly LITE_NAS_SENSOR_MONITOR_CONFIG_TARGET="${LITE_NAS_SENSOR_MONITOR_CONFIG_TARGET:-$LITE_NAS_SENSOR_MONITOR_CONFIG_DIR/sensor-monitor.conf}"
readonly LITE_NAS_SENSOR_MONITOR_NAMES_SOURCE="${LITE_NAS_SENSOR_MONITOR_NAMES_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/sensor-names.json}"
readonly LITE_NAS_SENSOR_MONITOR_NAMES_TARGET="${LITE_NAS_SENSOR_MONITOR_NAMES_TARGET:-$LITE_NAS_SENSOR_MONITOR_CONFIG_DIR/sensor-names.json}"
readonly LITE_NAS_SENSOR_MONITOR_UNIT_TEMPLATE="${LITE_NAS_SENSOR_MONITOR_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-sensor-monitor.service}"
readonly LITE_NAS_SENSOR_MONITOR_UNIT_TARGET="${LITE_NAS_SENSOR_MONITOR_UNIT_TARGET:-/etc/systemd/system/lite-nas-sensor-monitor.service}"
readonly LITE_NAS_SENSOR_MONITOR_UDEV_RULE_SOURCE="${LITE_NAS_SENSOR_MONITOR_UDEV_RULE_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/udev/rules.d/99-lite-nas-vcio.rules}"
readonly LITE_NAS_SENSOR_MONITOR_UDEV_RULE_TARGET="${LITE_NAS_SENSOR_MONITOR_UDEV_RULE_TARGET:-/etc/udev/rules.d/99-lite-nas-vcio.rules}"
readonly LITE_NAS_SENSOR_MONITOR_LOG_DIR="${LITE_NAS_SENSOR_MONITOR_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_SENSOR_MONITOR_LOG_FILE="${LITE_NAS_SENSOR_MONITOR_LOG_FILE:-$LITE_NAS_SENSOR_MONITOR_LOG_DIR/sensor-monitor.log}"
readonly LITE_NAS_SENSOR_MONITOR_ENV_FILE="${LITE_NAS_SENSOR_MONITOR_ENV_FILE:-/etc/lite-nas/sensor-monitor.env}"
readonly LITE_NAS_SENSOR_MONITOR_IMAGE="${LITE_NAS_SENSOR_MONITOR_IMAGE:-lite-nas/sensor-monitor:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_SENSOR_MONITOR_PROFILE="usr.libexec.lite-nas.sensor-monitor"

deploy.sensorMonitor.usage() {
	cat <<'MSG'
Usage: scripts/deploy-sensor-monitor.sh [options]

Options:
  --binary PATH       Use a binary as the local image build input.
  --no-start          Install files but do not enable or start the service.
  --skip-bootstrap    Install files without running LiteNAS bootstrap first.
  -h, --help          Show this help.
MSG
}

deploy.sensorMonitor.requireTools() {
	local tool
	for tool in getent groupadd install id useradd usermod systemctl; do
		log.requireCommand "$tool" "Install the required system tooling and retry." || return 1
	done
	deploy.containerizedGoService.requireTools
}

deploy.sensorMonitor.ensureRuntimeUser() {
	local group
	for group in "$LITE_NAS_SENSOR_MONITOR_CONFIG_GROUP" "$LITE_NAS_SENSOR_MONITOR_RUNTIME_GROUP"; do
		if ! getent group "$group" >/dev/null 2>&1; then
			groupadd --system "$group" || return 1
		fi
	done

	if ! id "$LITE_NAS_SENSOR_MONITOR_RUNTIME_USER" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin \
			--gid "$LITE_NAS_SENSOR_MONITOR_RUNTIME_GROUP" \
			--groups "$LITE_NAS_SENSOR_MONITOR_CONFIG_GROUP" "$LITE_NAS_SENSOR_MONITOR_RUNTIME_USER" || return 1
	else
		usermod --gid "$LITE_NAS_SENSOR_MONITOR_RUNTIME_GROUP" \
			--groups "$LITE_NAS_SENSOR_MONITOR_CONFIG_GROUP" "$LITE_NAS_SENSOR_MONITOR_RUNTIME_USER" || return 1
	fi
}

deploy.sensorMonitor.installConfig() {
	if [ ! -f "$LITE_NAS_SENSOR_MONITOR_CONFIG_SOURCE" ] || [ ! -f "$LITE_NAS_SENSOR_MONITOR_NAMES_SOURCE" ]; then
		log.error "Missing sensor-monitor configuration input."
		return 1
	fi

	install -d -m 0711 -o root -g "$LITE_NAS_SENSOR_MONITOR_CONFIG_GROUP" "$LITE_NAS_SENSOR_MONITOR_CONFIG_DIR" || return 1
	deploy.installMergedConfig "$LITE_NAS_SENSOR_MONITOR_CONFIG_SOURCE" \
		"$LITE_NAS_SENSOR_MONITOR_CONFIG_TARGET" "$LITE_NAS_SENSOR_MONITOR_RUNTIME_USER" \
		"$LITE_NAS_SENSOR_MONITOR_CONFIG_GROUP" || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_SENSOR_MONITOR_CONFIG_TARGET" messaging url \
		tls://lite-nas-nats:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_SENSOR_MONITOR_CONFIG_TARGET" sensors host_prefix \
		/mnt/host / || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_SENSOR_MONITOR_CONFIG_TARGET" logging file_path \
		/var/log/sensor-monitor.log /var/log/lite-nas/sensor-monitor.log || return 1

	if [ -L "$LITE_NAS_SENSOR_MONITOR_NAMES_TARGET" ] ||
		{ [ -e "$LITE_NAS_SENSOR_MONITOR_NAMES_TARGET" ] && [ ! -f "$LITE_NAS_SENSOR_MONITOR_NAMES_TARGET" ]; }; then
		log.error "Expected a regular sensor names file: $LITE_NAS_SENSOR_MONITOR_NAMES_TARGET"
		return 1
	fi
	if [ ! -e "$LITE_NAS_SENSOR_MONITOR_NAMES_TARGET" ]; then
		install -m 0644 -o root -g "$LITE_NAS_SENSOR_MONITOR_CONFIG_GROUP" \
			"$LITE_NAS_SENSOR_MONITOR_NAMES_SOURCE" "$LITE_NAS_SENSOR_MONITOR_NAMES_TARGET" || return 1
	fi
	chown root:"$LITE_NAS_SENSOR_MONITOR_CONFIG_GROUP" "$LITE_NAS_SENSOR_MONITOR_NAMES_TARGET" &&
		chmod 0644 "$LITE_NAS_SENSOR_MONITOR_NAMES_TARGET"
}

deploy.sensorMonitor.installLogTarget() {
	deploy.containerizedGoService.prepareLogTarget \
		"$LITE_NAS_SENSOR_MONITOR_RUNTIME_USER" "$LITE_NAS_SENSOR_MONITOR_RUNTIME_GROUP" \
		"$LITE_NAS_SENSOR_MONITOR_LOG_DIR" "$LITE_NAS_SENSOR_MONITOR_LOG_FILE"
}

deploy.sensorMonitor.installEnvironment() {
	local supplementary_groups=("$LITE_NAS_SENSOR_MONITOR_CONFIG_GROUP")
	if [ -c /dev/vcio ] || [ -c /dev/vcio_gencmd ]; then
		if ! getent group video >/dev/null 2>&1; then
			log.error "Raspberry Pi device exists but the video group is missing."
			return 1
		fi
		supplementary_groups+=(video)
	fi
	deploy.containerizedGoService.installEnvironment \
		"$LITE_NAS_SENSOR_MONITOR_RUNTIME_USER" "$LITE_NAS_SENSOR_MONITOR_RUNTIME_GROUP" \
		"$LITE_NAS_SENSOR_MONITOR_ENV_FILE" SENSOR_MONITOR "$LITE_NAS_SENSOR_MONITOR_IMAGE" \
		"${supplementary_groups[@]}"
}

deploy.sensorMonitor.installUdevRule() {
	if [ ! -f "$LITE_NAS_SENSOR_MONITOR_UDEV_RULE_SOURCE" ]; then
		log.error "Missing sensor-monitor udev rule: $LITE_NAS_SENSOR_MONITOR_UDEV_RULE_SOURCE"
		return 1
	fi
	install -D -o root -g root -m 0644 \
		"$LITE_NAS_SENSOR_MONITOR_UDEV_RULE_SOURCE" "$LITE_NAS_SENSOR_MONITOR_UDEV_RULE_TARGET"
}

deploy.sensorMonitor.enableAndStart() {
	if [ -c /dev/vcio ] || [ -c /dev/vcio_gencmd ]; then
		log.requireCommand udevadm "Install udev tooling and retry." || return 1
		udevadm control --reload-rules || return 1
		udevadm trigger --action=change --name-match=/dev/vcio --settle || return 1
	fi
	deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
	deploy.enableAndRefreshService "$LITE_NAS_SENSOR_MONITOR_SERVICE_NAME.service" || return 1
}

deploy.sensorMonitor.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_SENSOR_MONITOR_IMAGE_ARCHIVE:-}}"
	local rule_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/sensor-monitor.json"

	deploy.sensorMonitor.ensureRuntimeUser || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing \
		--user "$LITE_NAS_SENSOR_MONITOR_RUNTIME_USER" || return 1
	deploy.sensorMonitor.installConfig || return 1
	deploy.sensorMonitor.installLogTarget || return 1
	deploy.sensorMonitor.installEnvironment || return 1
	deploy.sensorMonitor.installUdevRule || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$LITE_NAS_SENSOR_MONITOR_IMAGE" \
		"$LITE_NAS_REPO_ROOT/docker/sensor-monitor/Dockerfile" sensor-monitor "$image_archive" || return 1
	deploy.containerizedGoService.installProfile "$LITE_NAS_SENSOR_MONITOR_PROFILE" || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_SENSOR_MONITOR_BINARY_TARGET" || return 1
	install -D -m 0755 "$LITE_NAS_REPO_ROOT/scripts/runtime/sensor-monitor-container.sh" \
		/usr/libexec/lite-nas/sensor-monitor-container || return 1
	deploy.containerizedGoService.installResourceSlice sensor-monitor "${LITE_NAS_SENSOR_MONITOR_UNIT_TARGET%/*}" || return 1
	install -D -m 0644 "$LITE_NAS_SENSOR_MONITOR_UNIT_TEMPLATE" "$LITE_NAS_SENSOR_MONITOR_UNIT_TARGET" || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn "$rule_source" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.sensorMonitor.enableAndStart || return 1
		return 0
	fi
	log.info "Skipping sensor-monitor enable/start."
}
