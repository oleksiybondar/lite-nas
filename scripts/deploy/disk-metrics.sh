#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly LITE_NAS_DISK_METRICS_SERVICE_NAME="${LITE_NAS_DISK_METRICS_SERVICE_NAME:-lite-nas-disk-metrics}"
readonly LITE_NAS_DISK_METRICS_RUNTIME_USER="${LITE_NAS_DISK_METRICS_RUNTIME_USER:-lite-nas-disk-metrics}"
readonly LITE_NAS_DISK_METRICS_RUNTIME_GROUP="${LITE_NAS_DISK_METRICS_RUNTIME_GROUP:-$LITE_NAS_DISK_METRICS_RUNTIME_USER}"
readonly LITE_NAS_DISK_METRICS_CONFIG_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly LITE_NAS_DISK_METRICS_BINARY_TARGET="${LITE_NAS_DISK_METRICS_BINARY_TARGET:-/usr/libexec/lite-nas/disk-metrics}"
readonly LITE_NAS_DISK_METRICS_CONFIG_DIR="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
readonly LITE_NAS_DISK_METRICS_CONFIG_SOURCE="${LITE_NAS_DISK_METRICS_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/disk-metrics.conf}"
readonly LITE_NAS_DISK_METRICS_CONFIG_TARGET="${LITE_NAS_DISK_METRICS_CONFIG_TARGET:-$LITE_NAS_DISK_METRICS_CONFIG_DIR/disk-metrics.conf}"
readonly LITE_NAS_DISK_METRICS_UNIT_TEMPLATE="${LITE_NAS_DISK_METRICS_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-disk-metrics.service}"
readonly LITE_NAS_DISK_METRICS_UNIT_TARGET="${LITE_NAS_DISK_METRICS_UNIT_TARGET:-/etc/systemd/system/lite-nas-disk-metrics.service}"
readonly LITE_NAS_DISK_METRICS_LOG_DIR="${LITE_NAS_DISK_METRICS_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_DISK_METRICS_LOG_FILE="${LITE_NAS_DISK_METRICS_LOG_FILE:-$LITE_NAS_DISK_METRICS_LOG_DIR/disk-metrics.log}"
readonly LITE_NAS_DISK_METRICS_LEGACY_LOG_FILE="/var/lib/lite-nas/disk-metrics.log"
readonly LITE_NAS_DISK_METRICS_ENV_FILE="${LITE_NAS_DISK_METRICS_ENV_FILE:-/etc/lite-nas/disk-metrics.env}"
readonly LITE_NAS_DISK_METRICS_IMAGE="${LITE_NAS_DISK_METRICS_IMAGE:-lite-nas/disk-metrics:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_DISK_METRICS_PROFILE="usr.libexec.lite-nas.disk-metrics"

deploy.diskMetrics.usage() {
	cat <<'MSG'
Usage: scripts/deploy-disk-metrics.sh [options]

Options:
  --binary PATH       Use a binary as the local image build input.
  --no-start          Install files but do not enable or start the service.
  --skip-bootstrap    Install files without running LiteNAS bootstrap first.
  -h, --help          Show this help.
MSG
}

deploy.diskMetrics.requireTools() {
	local tool
	for tool in getent groupadd install id useradd usermod systemctl; do
		log.requireCommand "$tool" "Install the required system tooling and retry." || return 1
	done
	deploy.containerizedGoService.requireTools
}

deploy.diskMetrics.ensureRuntimeUser() {
	local group
	for group in "$LITE_NAS_DISK_METRICS_CONFIG_GROUP" "$LITE_NAS_DISK_METRICS_RUNTIME_GROUP"; do
		if ! getent group "$group" >/dev/null 2>&1; then
			groupadd --system "$group" || return 1
		fi
	done

	if ! id "$LITE_NAS_DISK_METRICS_RUNTIME_USER" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin \
			--gid "$LITE_NAS_DISK_METRICS_RUNTIME_GROUP" \
			--groups "$LITE_NAS_DISK_METRICS_CONFIG_GROUP" "$LITE_NAS_DISK_METRICS_RUNTIME_USER" || return 1
	else
		usermod --gid "$LITE_NAS_DISK_METRICS_RUNTIME_GROUP" \
			--groups "$LITE_NAS_DISK_METRICS_CONFIG_GROUP" "$LITE_NAS_DISK_METRICS_RUNTIME_USER" || return 1
	fi
}

deploy.diskMetrics.installConfig() {
	if [ ! -f "$LITE_NAS_DISK_METRICS_CONFIG_SOURCE" ]; then
		log.error "Missing disk-metrics config source: $LITE_NAS_DISK_METRICS_CONFIG_SOURCE"
		return 1
	fi

	install -d -m 0711 -o root -g "$LITE_NAS_DISK_METRICS_CONFIG_GROUP" "$LITE_NAS_DISK_METRICS_CONFIG_DIR" || return 1
	deploy.installMergedConfig "$LITE_NAS_DISK_METRICS_CONFIG_SOURCE" \
		"$LITE_NAS_DISK_METRICS_CONFIG_TARGET" "$LITE_NAS_DISK_METRICS_RUNTIME_USER" \
		"$LITE_NAS_DISK_METRICS_CONFIG_GROUP" || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_DISK_METRICS_CONFIG_TARGET" messaging url \
		tls://lite-nas-nats:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_DISK_METRICS_CONFIG_TARGET" metrics host_prefix \
		/mnt/host / || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_DISK_METRICS_CONFIG_TARGET" logging file_path \
		/var/log/disk-metrics.log /var/log/lite-nas/disk-metrics.log
}

deploy.diskMetrics.installLogTarget() {
	deploy.containerizedGoService.prepareLogTarget \
		"$LITE_NAS_DISK_METRICS_RUNTIME_USER" "$LITE_NAS_DISK_METRICS_RUNTIME_GROUP" \
		"$LITE_NAS_DISK_METRICS_LOG_DIR" "$LITE_NAS_DISK_METRICS_LOG_FILE" || return 1
	if [ -f "$LITE_NAS_DISK_METRICS_LEGACY_LOG_FILE" ]; then
		cat "$LITE_NAS_DISK_METRICS_LEGACY_LOG_FILE" >>"$LITE_NAS_DISK_METRICS_LOG_FILE" || return 1
		rm -f -- "$LITE_NAS_DISK_METRICS_LEGACY_LOG_FILE" || return 1
	fi
}

deploy.diskMetrics.installEnvironment() {
	deploy.containerizedGoService.installEnvironment \
		"$LITE_NAS_DISK_METRICS_RUNTIME_USER" "$LITE_NAS_DISK_METRICS_RUNTIME_GROUP" \
		"$LITE_NAS_DISK_METRICS_ENV_FILE" DISK_METRICS "$LITE_NAS_DISK_METRICS_IMAGE" \
		"$LITE_NAS_DISK_METRICS_CONFIG_GROUP"
}

deploy.diskMetrics.enableAndStart() {
	deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
	deploy.enableAndRefreshService "$LITE_NAS_DISK_METRICS_SERVICE_NAME.service" || return 1
}

deploy.diskMetrics.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_DISK_METRICS_IMAGE_ARCHIVE:-}}"
	local rule_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/disk-metrics.json"

	deploy.diskMetrics.ensureRuntimeUser || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing \
		--user "$LITE_NAS_DISK_METRICS_RUNTIME_USER" || return 1
	deploy.diskMetrics.installConfig || return 1
	deploy.diskMetrics.installLogTarget || return 1
	deploy.diskMetrics.installEnvironment || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$LITE_NAS_DISK_METRICS_IMAGE" \
		"$LITE_NAS_REPO_ROOT/docker/disk-metrics/Dockerfile" disk-metrics "$image_archive" || return 1
	deploy.containerizedGoService.installProfile "$LITE_NAS_DISK_METRICS_PROFILE" || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_DISK_METRICS_BINARY_TARGET" || return 1
	deploy.containerizedGoService.installResourceSlice disk-metrics "${LITE_NAS_DISK_METRICS_UNIT_TARGET%/*}" || return 1
	install -D -m 0644 "$LITE_NAS_DISK_METRICS_UNIT_TEMPLATE" "$LITE_NAS_DISK_METRICS_UNIT_TARGET" || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn "$rule_source" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.diskMetrics.enableAndStart || return 1
		return 0
	fi
	log.info "Skipping disk-metrics enable/start."
}
