#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly LITE_NAS_PROCESS_METRICS_SERVICE_NAME="${LITE_NAS_PROCESS_METRICS_SERVICE_NAME:-lite-nas-process-metrics}"
readonly LITE_NAS_PROCESS_METRICS_RUNTIME_USER="${LITE_NAS_PROCESS_METRICS_RUNTIME_USER:-lite-nas-process-metrics}"
readonly LITE_NAS_PROCESS_METRICS_RUNTIME_GROUP="${LITE_NAS_PROCESS_METRICS_RUNTIME_GROUP:-$LITE_NAS_PROCESS_METRICS_RUNTIME_USER}"
readonly LITE_NAS_PROCESS_METRICS_CONFIG_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly LITE_NAS_PROCESS_METRICS_OPERATOR_GROUP="${LITE_NAS_OPERATOR_GROUP:-lite-nas-operator}"
readonly LITE_NAS_PROCESS_METRICS_BINARY_TARGET="${LITE_NAS_PROCESS_METRICS_BINARY_TARGET:-/usr/libexec/lite-nas/process-metrics}"
readonly LITE_NAS_PROCESS_METRICS_CONFIG_DIR="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
readonly LITE_NAS_PROCESS_METRICS_CONFIG_SOURCE="${LITE_NAS_PROCESS_METRICS_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/process-metrics.conf}"
readonly LITE_NAS_PROCESS_METRICS_CONFIG_TARGET="${LITE_NAS_PROCESS_METRICS_CONFIG_TARGET:-$LITE_NAS_PROCESS_METRICS_CONFIG_DIR/process-metrics.conf}"
readonly LITE_NAS_PROCESS_METRICS_UNIT_TEMPLATE="${LITE_NAS_PROCESS_METRICS_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-process-metrics.service}"
readonly LITE_NAS_PROCESS_METRICS_UNIT_TARGET="${LITE_NAS_PROCESS_METRICS_UNIT_TARGET:-/etc/systemd/system/lite-nas-process-metrics.service}"
readonly LITE_NAS_PROCESS_METRICS_LOG_DIR="${LITE_NAS_PROCESS_METRICS_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_PROCESS_METRICS_LOG_FILE="${LITE_NAS_PROCESS_METRICS_LOG_FILE:-$LITE_NAS_PROCESS_METRICS_LOG_DIR/process-metrics.log}"
readonly LITE_NAS_PROCESS_METRICS_LEGACY_LOG_FILE="/var/lib/lite-nas/process-metrics.log"
readonly LITE_NAS_PROCESS_METRICS_ENV_FILE="${LITE_NAS_PROCESS_METRICS_ENV_FILE:-/etc/lite-nas/process-metrics.env}"
readonly LITE_NAS_PROCESS_METRICS_IMAGE="${LITE_NAS_PROCESS_METRICS_IMAGE:-lite-nas/process-metrics:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_PROCESS_METRICS_PROFILE="usr.libexec.lite-nas.process-metrics"

deploy.processMetrics.requireTools() {
	local tool
	local tools=(
		getent
		groupadd
		id
		install
		cat
		rm
		systemctl
		useradd
		usermod
	)

	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required system tooling and retry." || return 1
	done
	deploy.containerizedGoService.requireTools
}

deploy.processMetrics.ensureGroup() {
	local group_name="$1"

	if getent group "$group_name" >/dev/null 2>&1; then
		return 0
	fi

	log.info "Creating system group: $group_name"
	groupadd --system "$group_name"
}

deploy.processMetrics.ensureRuntimeUser() {
	deploy.processMetrics.ensureGroup "$LITE_NAS_PROCESS_METRICS_CONFIG_GROUP" || return 1
	deploy.processMetrics.ensureGroup "$LITE_NAS_PROCESS_METRICS_RUNTIME_GROUP" || return 1
	deploy.processMetrics.ensureGroup "$LITE_NAS_PROCESS_METRICS_OPERATOR_GROUP" || return 1

	if ! id "$LITE_NAS_PROCESS_METRICS_RUNTIME_USER" >/dev/null 2>&1; then
		log.info "Creating system user: $LITE_NAS_PROCESS_METRICS_RUNTIME_USER"
		useradd \
			--system \
			--no-create-home \
			--home-dir /nonexistent \
			--shell /usr/sbin/nologin \
			--gid "$LITE_NAS_PROCESS_METRICS_RUNTIME_GROUP" \
			--groups "$LITE_NAS_PROCESS_METRICS_CONFIG_GROUP,$LITE_NAS_PROCESS_METRICS_OPERATOR_GROUP" \
			"$LITE_NAS_PROCESS_METRICS_RUNTIME_USER" || return 1
		return 0
	fi

	log.info "Updating system user groups: $LITE_NAS_PROCESS_METRICS_RUNTIME_USER"
	usermod \
		--gid "$LITE_NAS_PROCESS_METRICS_RUNTIME_GROUP" \
		--append \
		--groups "$LITE_NAS_PROCESS_METRICS_CONFIG_GROUP,$LITE_NAS_PROCESS_METRICS_OPERATOR_GROUP" \
		"$LITE_NAS_PROCESS_METRICS_RUNTIME_USER"
}

deploy.processMetrics.installConfig() {
	if [ ! -f "$LITE_NAS_PROCESS_METRICS_CONFIG_SOURCE" ]; then
		log.error "Missing process-metrics config source: $LITE_NAS_PROCESS_METRICS_CONFIG_SOURCE"
		return 1
	fi

	install -d -m 0711 -o root -g "$LITE_NAS_PROCESS_METRICS_CONFIG_GROUP" \
		"$LITE_NAS_PROCESS_METRICS_CONFIG_DIR" || return 1
	deploy.installMergedConfig "$LITE_NAS_PROCESS_METRICS_CONFIG_SOURCE" \
		"$LITE_NAS_PROCESS_METRICS_CONFIG_TARGET" \
		"$LITE_NAS_PROCESS_METRICS_RUNTIME_USER" \
		"$LITE_NAS_PROCESS_METRICS_CONFIG_GROUP" || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_PROCESS_METRICS_CONFIG_TARGET" messaging url \
		tls://lite-nas-nats:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_PROCESS_METRICS_CONFIG_TARGET" \
		process_metrics host_prefix /mnt/host / || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_PROCESS_METRICS_CONFIG_TARGET" \
		logging file_path /var/log/process-metrics.log \
		/var/log/lite-nas/process-metrics.log
}

deploy.processMetrics.installLogTarget() {
	deploy.containerizedGoService.prepareLogTarget \
		"$LITE_NAS_PROCESS_METRICS_RUNTIME_USER" \
		"$LITE_NAS_PROCESS_METRICS_RUNTIME_GROUP" \
		"$LITE_NAS_PROCESS_METRICS_LOG_DIR" \
		"$LITE_NAS_PROCESS_METRICS_LOG_FILE" || return 1

	if [ -L "$LITE_NAS_PROCESS_METRICS_LEGACY_LOG_FILE" ] ||
		{ [ -e "$LITE_NAS_PROCESS_METRICS_LEGACY_LOG_FILE" ] && [ ! -f "$LITE_NAS_PROCESS_METRICS_LEGACY_LOG_FILE" ]; }; then
		log.error "Expected a regular legacy process-metrics log: $LITE_NAS_PROCESS_METRICS_LEGACY_LOG_FILE"
		return 1
	fi
	if [ -f "$LITE_NAS_PROCESS_METRICS_LEGACY_LOG_FILE" ]; then
		cat "$LITE_NAS_PROCESS_METRICS_LEGACY_LOG_FILE" >>"$LITE_NAS_PROCESS_METRICS_LOG_FILE" || return 1
		rm -f -- "$LITE_NAS_PROCESS_METRICS_LEGACY_LOG_FILE" || return 1
	fi
}

deploy.processMetrics.installEnvironment() {
	deploy.containerizedGoService.installEnvironment \
		"$LITE_NAS_PROCESS_METRICS_RUNTIME_USER" \
		"$LITE_NAS_PROCESS_METRICS_RUNTIME_GROUP" \
		"$LITE_NAS_PROCESS_METRICS_ENV_FILE" PROCESS_METRICS \
		"$LITE_NAS_PROCESS_METRICS_IMAGE" \
		"$LITE_NAS_PROCESS_METRICS_CONFIG_GROUP"
}

deploy.processMetrics.installUnitFile() {
	if [ ! -f "$LITE_NAS_PROCESS_METRICS_UNIT_TEMPLATE" ]; then
		log.error "Missing systemd unit template: $LITE_NAS_PROCESS_METRICS_UNIT_TEMPLATE"
		return 1
	fi

	deploy.containerizedGoService.installResourceSlice process-metrics "${LITE_NAS_PROCESS_METRICS_UNIT_TARGET%/*}" || return 1
	install -D -m 0644 "$LITE_NAS_PROCESS_METRICS_UNIT_TEMPLATE" "$LITE_NAS_PROCESS_METRICS_UNIT_TARGET"
}

deploy.processMetrics.enableAndStart() {
	deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
	deploy.enableAndRefreshService "$LITE_NAS_PROCESS_METRICS_SERVICE_NAME.service"
}

deploy.processMetrics.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_PROCESS_METRICS_IMAGE_ARCHIVE:-}}"
	local rule_source="$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/process-metrics.json"

	deploy.processMetrics.ensureRuntimeUser || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing \
		--user "$LITE_NAS_PROCESS_METRICS_RUNTIME_USER" || return 1
	deploy.processMetrics.installConfig || return 1
	deploy.processMetrics.installLogTarget || return 1
	deploy.processMetrics.installEnvironment || return 1
	deploy.processMetrics.installUnitFile || return 1
	deploy.containerizedGoService.installImage "$source_binary" \
		"$LITE_NAS_PROCESS_METRICS_IMAGE" \
		"$LITE_NAS_REPO_ROOT/docker/process-metrics/Dockerfile" \
		process-metrics "$image_archive" || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] &&
		deploy.hasUsableSystemd &&
		systemctl cat "$LITE_NAS_PROCESS_METRICS_SERVICE_NAME.service" >/dev/null 2>&1; then
		systemctl stop "$LITE_NAS_PROCESS_METRICS_SERVICE_NAME.service" || return 1
	fi
	deploy.containerizedGoService.removeLegacyProfile \
		"/etc/apparmor.d/$LITE_NAS_PROCESS_METRICS_PROFILE" \
		"$LITE_NAS_PROCESS_METRICS_PROFILE" || return 1
	deploy.containerizedGoService.installProfile "$LITE_NAS_PROCESS_METRICS_PROFILE" || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_PROCESS_METRICS_BINARY_TARGET" || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn "$rule_source" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.processMetrics.enableAndStart || return 1
		return 0
	fi

	log.info "Skipping process-metrics enable/start."
}
