#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/admin-panel-assets.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/nginx.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/nginx-container.sh"

readonly LITE_NAS_WEB_GATEWAY_SERVICE_NAME="${LITE_NAS_WEB_GATEWAY_SERVICE_NAME:-lite-nas-web-gateway}"
readonly LITE_NAS_WEB_GATEWAY_RUNTIME_USER="${LITE_NAS_WEB_GATEWAY_RUNTIME_USER:-lite-nas-web-gateway}"
readonly LITE_NAS_WEB_GATEWAY_RUNTIME_GROUP="${LITE_NAS_WEB_GATEWAY_RUNTIME_GROUP:-$LITE_NAS_WEB_GATEWAY_RUNTIME_USER}"
readonly LITE_NAS_WEB_GATEWAY_CONFIG_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly LITE_NAS_WEB_GATEWAY_BINARY_TARGET="${LITE_NAS_WEB_GATEWAY_BINARY_TARGET:-/usr/libexec/lite-nas/web-gateway}"
readonly LITE_NAS_WEB_GATEWAY_ENV_FILE="${LITE_NAS_WEB_GATEWAY_ENV_FILE:-/etc/lite-nas/web-gateway.env}"
readonly LITE_NAS_WEB_GATEWAY_IMAGE="${LITE_NAS_WEB_GATEWAY_IMAGE:-lite-nas/web-gateway:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_WEB_GATEWAY_CONFIG_DIR="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
readonly LITE_NAS_WEB_GATEWAY_CONFIG_SOURCE="${LITE_NAS_WEB_GATEWAY_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/web-gateway.conf}"
readonly LITE_NAS_WEB_GATEWAY_CONFIG_TARGET="${LITE_NAS_WEB_GATEWAY_CONFIG_TARGET:-$LITE_NAS_WEB_GATEWAY_CONFIG_DIR/web-gateway.conf}"
readonly LITE_NAS_WEB_GATEWAY_UNIT_TEMPLATE="${LITE_NAS_WEB_GATEWAY_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-web-gateway.service}"
readonly LITE_NAS_WEB_GATEWAY_UNIT_TARGET="${LITE_NAS_WEB_GATEWAY_UNIT_TARGET:-/etc/systemd/system/lite-nas-web-gateway.service}"
readonly LITE_NAS_WEB_GATEWAY_LOG_DIR="${LITE_NAS_WEB_GATEWAY_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_WEB_GATEWAY_LOG_FILE="${LITE_NAS_WEB_GATEWAY_LOG_FILE:-$LITE_NAS_WEB_GATEWAY_LOG_DIR/web-gateway.log}"
readonly LITE_NAS_WEB_GATEWAY_LEGACY_LOG_FILE="/var/lib/lite-nas/web-gateway.log"
readonly LITE_NAS_WEB_GATEWAY_SHARE_ROOT="${LITE_NAS_WEB_GATEWAY_SHARE_ROOT:-/usr/share/lite-nas/web-gateway}"
LITE_NAS_WEB_GATEWAY_ASSETS_SOURCE="${LITE_NAS_WEB_GATEWAY_ASSETS_SOURCE:-$LITE_NAS_REPO_ROOT/.build/admin-panel}"

deploy.webGateway.usage() {
	cat <<'MSG'
Usage: scripts/deploy-web-gateway.sh [options]

Options:
  --binary PATH       Install an existing binary instead of building one.
  --assets-source PATH
                      Install frontend assets from a Vite build output directory.
  --no-start          Install files but do not enable or start the service.
  --skip-bootstrap    Install files without running LiteNAS bootstrap first.
  -h, --help          Show this help.
MSG
}

deploy.webGateway.requireTools() {
	deploy.containerizedGoService.requireTools || return 1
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

	deploy.nginx.requireTools
}

deploy.webGateway.ensureGroup() {
	local group_name="$1"

	if getent group "$group_name" >/dev/null 2>&1; then
		return 0
	fi

	log.info "Creating system group: $group_name"
	groupadd --system "$group_name"
}

deploy.webGateway.ensureRuntimeUser() {
	deploy.webGateway.ensureGroup "$LITE_NAS_WEB_GATEWAY_CONFIG_GROUP"
	deploy.webGateway.ensureGroup "$LITE_NAS_WEB_GATEWAY_RUNTIME_GROUP"

	if ! id "$LITE_NAS_WEB_GATEWAY_RUNTIME_USER" >/dev/null 2>&1; then
		log.info "Creating system user: $LITE_NAS_WEB_GATEWAY_RUNTIME_USER"
		useradd \
			--system \
			--no-create-home \
			--home-dir /nonexistent \
			--shell /usr/sbin/nologin \
			--gid "$LITE_NAS_WEB_GATEWAY_RUNTIME_GROUP" \
			--groups "$LITE_NAS_WEB_GATEWAY_CONFIG_GROUP" \
			"$LITE_NAS_WEB_GATEWAY_RUNTIME_USER"
		return 0
	fi

	log.info "Updating system user groups: $LITE_NAS_WEB_GATEWAY_RUNTIME_USER"
	usermod \
		--gid "$LITE_NAS_WEB_GATEWAY_RUNTIME_GROUP" \
		--append \
		--groups "$LITE_NAS_WEB_GATEWAY_CONFIG_GROUP" \
		"$LITE_NAS_WEB_GATEWAY_RUNTIME_USER"
}

deploy.webGateway.installConfig() {
	if [ ! -f "$LITE_NAS_WEB_GATEWAY_CONFIG_SOURCE" ]; then
		log.error "Missing web-gateway config source: $LITE_NAS_WEB_GATEWAY_CONFIG_SOURCE"
		exit 1
	fi

	install -d -m 0711 -o root -g "$LITE_NAS_WEB_GATEWAY_CONFIG_GROUP" "$LITE_NAS_WEB_GATEWAY_CONFIG_DIR"
	deploy.installMergedConfig "$LITE_NAS_WEB_GATEWAY_CONFIG_SOURCE" "$LITE_NAS_WEB_GATEWAY_CONFIG_TARGET" "$LITE_NAS_WEB_GATEWAY_RUNTIME_USER" "$LITE_NAS_WEB_GATEWAY_CONFIG_GROUP"
}

deploy.webGateway.installSharedAssets() {
	adminPanelAssets.installFlat "$LITE_NAS_WEB_GATEWAY_ASSETS_SOURCE" "$LITE_NAS_WEB_GATEWAY_SHARE_ROOT/assets"
	chown -R root:root "$LITE_NAS_WEB_GATEWAY_SHARE_ROOT"
	find "$LITE_NAS_WEB_GATEWAY_SHARE_ROOT" -type d -exec chmod 0755 {} +
	find "$LITE_NAS_WEB_GATEWAY_SHARE_ROOT" -type f -exec chmod 0644 {} +
}

deploy.webGateway.installLogTarget() {
	deploy.containerizedGoService.prepareLogTarget \
		"$LITE_NAS_WEB_GATEWAY_RUNTIME_USER" "$LITE_NAS_WEB_GATEWAY_RUNTIME_GROUP" \
		"$LITE_NAS_WEB_GATEWAY_LOG_DIR" "$LITE_NAS_WEB_GATEWAY_LOG_FILE" || return 1
	if [ -f "$LITE_NAS_WEB_GATEWAY_LEGACY_LOG_FILE" ]; then
		cat "$LITE_NAS_WEB_GATEWAY_LEGACY_LOG_FILE" >>"$LITE_NAS_WEB_GATEWAY_LOG_FILE" || return 1
		rm -f -- "$LITE_NAS_WEB_GATEWAY_LEGACY_LOG_FILE" || return 1
	fi
}

deploy.webGateway.installUnitFile() {
	if [ ! -f "$LITE_NAS_WEB_GATEWAY_UNIT_TEMPLATE" ]; then
		log.error "Missing systemd unit template: $LITE_NAS_WEB_GATEWAY_UNIT_TEMPLATE"
		exit 1
	fi

	deploy.containerizedGoService.installResourceSlice web-gateway "${LITE_NAS_WEB_GATEWAY_UNIT_TARGET%/*}" || return 1
	install -D -m 0644 "$LITE_NAS_WEB_GATEWAY_UNIT_TEMPLATE" "$LITE_NAS_WEB_GATEWAY_UNIT_TARGET"
}

deploy.webGateway.enableAndStart() {
	deploy.enableAndRefreshService "$LITE_NAS_WEB_GATEWAY_SERVICE_NAME.service"
}

deploy.webGateway.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_WEB_GATEWAY_IMAGE_ARCHIVE:-}}"
	local legacy_profile="/etc/apparmor.d/usr.libexec.lite-nas.web-gateway"
	local unit="$LITE_NAS_WEB_GATEWAY_SERVICE_NAME.service"

	deploy.containerizedGoService.requireTools || return 1
	deploy.webGateway.ensureRuntimeUser || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$LITE_NAS_WEB_GATEWAY_IMAGE" \
		"$LITE_NAS_REPO_ROOT/docker/web-gateway/Dockerfile" web-gateway "$image_archive" || return 1
	deploy.containerizedGoService.installProfile usr.libexec.lite-nas.web-gateway-container || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] &&
		{ [ -e "$legacy_profile" ] || [ -e "$LITE_NAS_WEB_GATEWAY_BINARY_TARGET" ]; } &&
		deploy.hasUsableSystemd && systemctl is-active --quiet "$unit"; then
		systemctl stop "$unit" || return 1
	fi
	deploy.webGateway.installConfig || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_WEB_GATEWAY_CONFIG_TARGET" http address 172.30.83.4:9090 127.0.0.1:9090 || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_WEB_GATEWAY_CONFIG_TARGET" messaging url tls://lite-nas-nats-operational:4222 tls://127.0.0.1:4222 || return 1
	deploy.webGateway.installSharedAssets || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_WEB_GATEWAY_CONFIG_TARGET" \
		logging file_path /var/log/web-gateway.log /var/log/lite-nas/web-gateway.log || return 1
	deploy.webGateway.installLogTarget || return 1
	deploy.containerizedGoService.installEnvironment \
		"$LITE_NAS_WEB_GATEWAY_RUNTIME_USER" "$LITE_NAS_WEB_GATEWAY_RUNTIME_GROUP" \
		"$LITE_NAS_WEB_GATEWAY_ENV_FILE" WEB_GATEWAY "$LITE_NAS_WEB_GATEWAY_IMAGE" \
		"$LITE_NAS_WEB_GATEWAY_CONFIG_GROUP" || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn \
		"$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/web-gateway.json" || return 1
	deploy.webGateway.installUnitFile || return 1
	deploy.containerizedGoService.removeLegacyProfile "$legacy_profile" /usr/libexec/lite-nas/web-gateway || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_WEB_GATEWAY_BINARY_TARGET" || return 1
	deploy.nginx.deploy 0 || return 1
	deploy.nginxContainer.deploy 0 || return 1

	if [ "$should_start" = "1" ]; then
		deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
		deploy.nginx.validateConfig || return 1
		deploy.webGateway.enableAndStart || return 1
		deploy.nginx.enableAndStart || return 1
		return 0
	fi

	log.info "Skipping web-gateway enable/start."
}
