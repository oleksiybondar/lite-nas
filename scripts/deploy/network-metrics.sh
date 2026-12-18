#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly LITE_NAS_NETWORK_METRICS_SERVICE_NAME="${LITE_NAS_NETWORK_METRICS_SERVICE_NAME:-lite-nas-network-metrics}"
readonly LITE_NAS_NETWORK_METRICS_RUNTIME_USER="${LITE_NAS_NETWORK_METRICS_RUNTIME_USER:-lite-nas-network-metrics}"
readonly LITE_NAS_NETWORK_METRICS_RUNTIME_GROUP="${LITE_NAS_NETWORK_METRICS_RUNTIME_GROUP:-$LITE_NAS_NETWORK_METRICS_RUNTIME_USER}"
readonly LITE_NAS_NETWORK_METRICS_CONFIG_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly LITE_NAS_NETWORK_METRICS_OPERATOR_GROUP="${LITE_NAS_OPERATOR_GROUP:-lite-nas-operator}"
readonly LITE_NAS_NETWORK_METRICS_BINARY_TARGET="${LITE_NAS_NETWORK_METRICS_BINARY_TARGET:-/usr/libexec/lite-nas/network-metrics}"
readonly LITE_NAS_NETWORK_METRICS_CONFIG_DIR="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
readonly LITE_NAS_NETWORK_METRICS_CONFIG_SOURCE="${LITE_NAS_NETWORK_METRICS_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/network-metrics.conf}"
readonly LITE_NAS_NETWORK_METRICS_CONFIG_TARGET="${LITE_NAS_NETWORK_METRICS_CONFIG_TARGET:-$LITE_NAS_NETWORK_METRICS_CONFIG_DIR/network-metrics.conf}"
readonly LITE_NAS_NETWORK_METRICS_UNIT_TEMPLATE="${LITE_NAS_NETWORK_METRICS_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-network-metrics.service}"
readonly LITE_NAS_NETWORK_METRICS_UNIT_TARGET="${LITE_NAS_NETWORK_METRICS_UNIT_TARGET:-/etc/systemd/system/lite-nas-network-metrics.service}"
readonly LITE_NAS_NETWORK_METRICS_LOG_DIR="${LITE_NAS_NETWORK_METRICS_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_NETWORK_METRICS_LOG_FILE="${LITE_NAS_NETWORK_METRICS_LOG_FILE:-$LITE_NAS_NETWORK_METRICS_LOG_DIR/network-metrics.log}"
readonly LITE_NAS_NETWORK_METRICS_LEGACY_LOG_FILE="/var/lib/lite-nas/network-metrics.log"
readonly LITE_NAS_NETWORK_METRICS_HOST_LOG_FILE="/var/log/lite-nas/network-metrics.log"
readonly LITE_NAS_NETWORK_METRICS_OLD_CONTAINER_LOG_FILE="/var/log/container-logs/lite-nas-network-metrics/network-metrics.log"
readonly LITE_NAS_NETWORK_METRICS_ENV_FILE="${LITE_NAS_NETWORK_METRICS_ENV_FILE:-/etc/lite-nas/network-metrics.env}"
readonly LITE_NAS_NETWORK_METRICS_IMAGE="${LITE_NAS_NETWORK_METRICS_IMAGE:-lite-nas/network-metrics:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_NETWORK_METRICS_PROFILE="usr.libexec.lite-nas.network-metrics"

deploy.networkMetrics.usage() {
	cat <<'MSG'
Usage: scripts/deploy-network-metrics.sh [options]

Options:
  --binary PATH       Install an existing binary instead of building one.
  --no-start          Install files but do not enable or start the service.
  --skip-bootstrap    Install files without running LiteNAS bootstrap first.
  -h, --help          Show this help.
MSG
}

deploy.networkMetrics.requireTools() {
	local tool
	local tools=(
		getent
		groupadd
		install
		cat
		chmod
		chown
		realpath
		rm
		systemctl
		touch
		useradd
		usermod
	)

	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required system tooling and retry."
	done
}

deploy.networkMetrics.ensureGroup() {
	local group_name="$1"

	if getent group "$group_name" >/dev/null 2>&1; then
		return 0
	fi

	log.info "Creating system group: $group_name"
	groupadd --system "$group_name"
}

deploy.networkMetrics.ensureRuntimeUser() {
	deploy.networkMetrics.ensureGroup "$LITE_NAS_NETWORK_METRICS_CONFIG_GROUP"
	deploy.networkMetrics.ensureGroup "$LITE_NAS_NETWORK_METRICS_RUNTIME_GROUP"
	deploy.networkMetrics.ensureGroup "$LITE_NAS_NETWORK_METRICS_OPERATOR_GROUP"

	if ! id "$LITE_NAS_NETWORK_METRICS_RUNTIME_USER" >/dev/null 2>&1; then
		log.info "Creating system user: $LITE_NAS_NETWORK_METRICS_RUNTIME_USER"
		useradd \
			--system \
			--no-create-home \
			--home-dir /nonexistent \
			--shell /usr/sbin/nologin \
			--gid "$LITE_NAS_NETWORK_METRICS_RUNTIME_GROUP" \
			--groups "$LITE_NAS_NETWORK_METRICS_CONFIG_GROUP,$LITE_NAS_NETWORK_METRICS_OPERATOR_GROUP" \
			"$LITE_NAS_NETWORK_METRICS_RUNTIME_USER"
		return 0
	fi

	log.info "Updating system user groups: $LITE_NAS_NETWORK_METRICS_RUNTIME_USER"
	usermod \
		--gid "$LITE_NAS_NETWORK_METRICS_RUNTIME_GROUP" \
		--append \
		--groups "$LITE_NAS_NETWORK_METRICS_CONFIG_GROUP,$LITE_NAS_NETWORK_METRICS_OPERATOR_GROUP" \
		"$LITE_NAS_NETWORK_METRICS_RUNTIME_USER"
}

deploy.networkMetrics.installBinary() {
	local source_binary="$1"
	local target_dir

	if [ ! -f "$source_binary" ]; then
		log.error "Missing network-metrics binary: $source_binary"
		exit 1
	fi

	target_dir="$(dirname "$LITE_NAS_NETWORK_METRICS_BINARY_TARGET")"
	install -d -m 0755 "$target_dir"

	if [ "$(realpath "$source_binary")" = "$(realpath -m "$LITE_NAS_NETWORK_METRICS_BINARY_TARGET")" ]; then
		chmod 0755 "$LITE_NAS_NETWORK_METRICS_BINARY_TARGET"
		return 0
	fi

	install -m 0755 "$source_binary" "$LITE_NAS_NETWORK_METRICS_BINARY_TARGET"
}

deploy.networkMetrics.installConfig() {
	if [ ! -f "$LITE_NAS_NETWORK_METRICS_CONFIG_SOURCE" ]; then
		log.error "Missing network-metrics config source: $LITE_NAS_NETWORK_METRICS_CONFIG_SOURCE"
		exit 1
	fi

	install -d -m 0711 -o root -g "$LITE_NAS_NETWORK_METRICS_CONFIG_GROUP" "$LITE_NAS_NETWORK_METRICS_CONFIG_DIR"
	deploy.installMergedConfig "$LITE_NAS_NETWORK_METRICS_CONFIG_SOURCE" "$LITE_NAS_NETWORK_METRICS_CONFIG_TARGET" "$LITE_NAS_NETWORK_METRICS_RUNTIME_USER" "$LITE_NAS_NETWORK_METRICS_CONFIG_GROUP" || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_NETWORK_METRICS_CONFIG_TARGET" messaging url \
		tls://lite-nas-nats:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_NETWORK_METRICS_CONFIG_TARGET" metrics host_prefix \
		/mnt/host / || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_NETWORK_METRICS_CONFIG_TARGET" logging file_path \
		/var/log/network-metrics.log /var/log/lite-nas/network-metrics.log || return 1
}

deploy.networkMetrics.installLogTarget() {
	deploy.containerizedGoService.prepareLogTarget \
		"$LITE_NAS_NETWORK_METRICS_RUNTIME_USER" \
		"$LITE_NAS_NETWORK_METRICS_RUNTIME_GROUP" \
		"$LITE_NAS_NETWORK_METRICS_LOG_DIR" \
		"$LITE_NAS_NETWORK_METRICS_LOG_FILE" \
		"$LITE_NAS_NETWORK_METRICS_OLD_CONTAINER_LOG_FILE" || return 1

	if [ -f "$LITE_NAS_NETWORK_METRICS_LEGACY_LOG_FILE" ]; then
		cat "$LITE_NAS_NETWORK_METRICS_LEGACY_LOG_FILE" >>"$LITE_NAS_NETWORK_METRICS_HOST_LOG_FILE" || return 1
		rm -f "$LITE_NAS_NETWORK_METRICS_LEGACY_LOG_FILE" || return 1
	fi
}

deploy.networkMetrics.installEnvironment() {
	deploy.containerizedGoService.installEnvironment \
		"$LITE_NAS_NETWORK_METRICS_RUNTIME_USER" \
		"$LITE_NAS_NETWORK_METRICS_RUNTIME_GROUP" \
		"$LITE_NAS_NETWORK_METRICS_ENV_FILE" NETWORK_METRICS \
		"$LITE_NAS_NETWORK_METRICS_IMAGE" \
		"$LITE_NAS_NETWORK_METRICS_CONFIG_GROUP"
}

deploy.networkMetrics.installUnitFile() {
	if [ ! -f "$LITE_NAS_NETWORK_METRICS_UNIT_TEMPLATE" ]; then
		log.error "Missing systemd unit template: $LITE_NAS_NETWORK_METRICS_UNIT_TEMPLATE"
		exit 1
	fi

	deploy.containerizedGoService.installResourceSlice network-metrics "${LITE_NAS_NETWORK_METRICS_UNIT_TARGET%/*}" || return 1
	install -D -m 0644 "$LITE_NAS_NETWORK_METRICS_UNIT_TEMPLATE" "$LITE_NAS_NETWORK_METRICS_UNIT_TARGET"
}

deploy.networkMetrics.enableAndStart() {
	deploy.enableAndRefreshService "$LITE_NAS_NETWORK_METRICS_SERVICE_NAME.service"
}

deploy.networkMetrics.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_NETWORK_METRICS_IMAGE_ARCHIVE:-}}"

	deploy.containerizedGoService.requireTools || return 1
	deploy.networkMetrics.ensureRuntimeUser || return 1
	deploy.networkMetrics.installConfig || return 1
	deploy.networkMetrics.installLogTarget || return 1
	deploy.networkMetrics.installEnvironment || return 1
	deploy.networkMetrics.installUnitFile || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$LITE_NAS_NETWORK_METRICS_IMAGE" \
		"$LITE_NAS_REPO_ROOT/docker/network-metrics/Dockerfile" network-metrics "$image_archive" || return 1
	deploy.containerizedGoService.installProfile "$LITE_NAS_NETWORK_METRICS_PROFILE" || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_NETWORK_METRICS_BINARY_TARGET" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.networkMetrics.enableAndStart || return 1
		return 0
	fi

	log.info "Skipping network-metrics enable/start."
}
