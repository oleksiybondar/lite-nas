#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly LITE_NAS_SECURITY_LOGGING_MANAGER_SERVICE_NAME="${LITE_NAS_SECURITY_LOGGING_MANAGER_SERVICE_NAME:-lite-nas-security-logging-manager}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_USER="${LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_USER:-lite-nas-sec-log-mgr}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_GROUP="${LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_GROUP:-$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_USER}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_ACCESS_GROUP="${LITE_NAS_SECURITY_LOGGING_MANAGER_ACCESS_GROUP:-lite-nas-security}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_BINARY_TARGET="${LITE_NAS_SECURITY_LOGGING_MANAGER_BINARY_TARGET:-/usr/libexec/lite-nas/security-logging-manager}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_DIR="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_SOURCE="${LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/security-logging-manager.conf}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_TARGET="${LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_TARGET:-$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_DIR/security-logging-manager.conf}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_UNIT_TEMPLATE="${LITE_NAS_SECURITY_LOGGING_MANAGER_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-security-logging-manager.service}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_UNIT_TARGET="${LITE_NAS_SECURITY_LOGGING_MANAGER_UNIT_TARGET:-/etc/systemd/system/lite-nas-security-logging-manager.service}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_LOG_DIR="${LITE_NAS_SECURITY_LOGGING_MANAGER_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_LOG_FILE="${LITE_NAS_SECURITY_LOGGING_MANAGER_LOG_FILE:-$LITE_NAS_SECURITY_LOGGING_MANAGER_LOG_DIR/security-logging-manager.log}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_LEGACY_LOG_FILE="/var/lib/lite-nas/security-logging-manager.log"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_HOST_LOG_FILE="/var/log/lite-nas/security-logging-manager.log"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_OLD_CONTAINER_LOG_FILE="/var/log/container-logs/lite-nas-security-logging-manager/security-logging-manager.log"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_DB_DIR="${LITE_NAS_SECURITY_LOGGING_MANAGER_DB_DIR:-/var/lib/lite-nas/security-logging-manager}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_DB_FILE="${LITE_NAS_SECURITY_LOGGING_MANAGER_DB_FILE:-$LITE_NAS_SECURITY_LOGGING_MANAGER_DB_DIR/log.db}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_ENV_FILE="${LITE_NAS_SECURITY_LOGGING_MANAGER_ENV_FILE:-/etc/lite-nas/security-logging-manager.env}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_IMAGE="${LITE_NAS_SECURITY_LOGGING_MANAGER_IMAGE:-lite-nas/security-logging-manager:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_SECURITY_LOGGING_MANAGER_PROFILE="usr.libexec.lite-nas.security-logging-manager"

deploy.securityLoggingManager.requireTools() {
	local tool
	local tools=(getent groupadd install cat chmod chown realpath rm systemctl touch useradd usermod)
	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required system tooling and retry."
	done
}

deploy.securityLoggingManager.ensureGroup() {
	local group_name="$1"
	if getent group "$group_name" >/dev/null 2>&1; then
		return 0
	fi
	groupadd --system "$group_name"
}

deploy.securityLoggingManager.ensureRuntimeUser() {
	deploy.securityLoggingManager.ensureGroup "$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_GROUP"
	deploy.securityLoggingManager.ensureGroup "$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_GROUP"
	deploy.securityLoggingManager.ensureGroup "$LITE_NAS_SECURITY_LOGGING_MANAGER_ACCESS_GROUP"
	if ! id "$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_USER" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin \
			--gid "$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_GROUP" \
			--groups "$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_GROUP,$LITE_NAS_SECURITY_LOGGING_MANAGER_ACCESS_GROUP" \
			"$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_USER"
		return 0
	fi
	usermod --gid "$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_GROUP" --append \
		--groups "$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_GROUP,$LITE_NAS_SECURITY_LOGGING_MANAGER_ACCESS_GROUP" \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_USER"
}

deploy.securityLoggingManager.installBinary() {
	local source_binary="$1"
	local target_dir
	if [ ! -f "$source_binary" ]; then
		log.error "Missing security-logging-manager binary: $source_binary"
		exit 1
	fi
	target_dir="$(dirname "$LITE_NAS_SECURITY_LOGGING_MANAGER_BINARY_TARGET")"
	install -d -m 0755 "$target_dir"
	if [ "$(realpath "$source_binary")" = "$(realpath -m "$LITE_NAS_SECURITY_LOGGING_MANAGER_BINARY_TARGET")" ]; then
		chmod 0755 "$LITE_NAS_SECURITY_LOGGING_MANAGER_BINARY_TARGET"
		return 0
	fi
	install -m 0755 "$source_binary" "$LITE_NAS_SECURITY_LOGGING_MANAGER_BINARY_TARGET"
}

deploy.securityLoggingManager.installConfig() {
	if [ ! -f "$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_SOURCE" ]; then
		log.error "Missing security-logging-manager config source: $LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_SOURCE"
		exit 1
	fi
	install -d -m 0711 -o root -g "$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_GROUP" "$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_DIR"
	deploy.installMergedConfig "$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_SOURCE" "$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_TARGET" "$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_USER" "$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_GROUP" || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_TARGET" messaging url \
		tls://lite-nas-nats-security:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_TARGET" logging file_path \
		/var/log/security-logging-manager.log /var/log/lite-nas/security-logging-manager.log || return 1
}

deploy.securityLoggingManager.installLogTarget() {
	deploy.containerizedGoService.prepareLogTarget \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_USER" \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_GROUP" \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_LOG_DIR" \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_LOG_FILE" \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_OLD_CONTAINER_LOG_FILE" || return 1

	if [ -f "$LITE_NAS_SECURITY_LOGGING_MANAGER_LEGACY_LOG_FILE" ]; then
		cat "$LITE_NAS_SECURITY_LOGGING_MANAGER_LEGACY_LOG_FILE" >>"$LITE_NAS_SECURITY_LOGGING_MANAGER_HOST_LOG_FILE" || return 1
		rm -f "$LITE_NAS_SECURITY_LOGGING_MANAGER_LEGACY_LOG_FILE" || return 1
	fi
}

deploy.securityLoggingManager.installEnvironment() {
	deploy.containerizedGoService.installEnvironment \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_USER" \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_GROUP" \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_ENV_FILE" SECURITY_LOGGING_MANAGER \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_IMAGE" \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_CONFIG_GROUP" \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_ACCESS_GROUP"
}

deploy.securityLoggingManager.installDBTarget() {
	install -d -m 0700 -o "$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_USER" -g "$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_GROUP" \
		"$LITE_NAS_SECURITY_LOGGING_MANAGER_DB_DIR"
	if [ ! -f "$LITE_NAS_SECURITY_LOGGING_MANAGER_DB_FILE" ]; then
		install -m 0600 -o "$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_USER" -g "$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_GROUP" \
			/dev/null "$LITE_NAS_SECURITY_LOGGING_MANAGER_DB_FILE"
		return 0
	fi
	chown "$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_USER:$LITE_NAS_SECURITY_LOGGING_MANAGER_RUNTIME_GROUP" "$LITE_NAS_SECURITY_LOGGING_MANAGER_DB_FILE"
	chmod 0600 "$LITE_NAS_SECURITY_LOGGING_MANAGER_DB_FILE"
}

deploy.securityLoggingManager.installUnitFile() {
	if [ ! -f "$LITE_NAS_SECURITY_LOGGING_MANAGER_UNIT_TEMPLATE" ]; then
		log.error "Missing systemd unit template: $LITE_NAS_SECURITY_LOGGING_MANAGER_UNIT_TEMPLATE"
		exit 1
	fi
	deploy.containerizedGoService.installResourceSlice security-logging-manager "${LITE_NAS_SECURITY_LOGGING_MANAGER_UNIT_TARGET%/*}" || return 1
	install -D -m 0644 "$LITE_NAS_SECURITY_LOGGING_MANAGER_UNIT_TEMPLATE" "$LITE_NAS_SECURITY_LOGGING_MANAGER_UNIT_TARGET"
}

deploy.securityLoggingManager.enableAndStart() {
	deploy.enableAndRefreshService "$LITE_NAS_SECURITY_LOGGING_MANAGER_SERVICE_NAME.service"
}

deploy.securityLoggingManager.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_SECURITY_LOGGING_MANAGER_IMAGE_ARCHIVE:-}}"
	deploy.containerizedGoService.requireTools || return 1
	deploy.securityLoggingManager.ensureRuntimeUser || return 1
	deploy.securityLoggingManager.installConfig || return 1
	deploy.securityLoggingManager.installLogTarget || return 1
	deploy.securityLoggingManager.installDBTarget || return 1
	deploy.securityLoggingManager.installEnvironment || return 1
	deploy.securityLoggingManager.installUnitFile || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$LITE_NAS_SECURITY_LOGGING_MANAGER_IMAGE" \
		"$LITE_NAS_REPO_ROOT/docker/security-logging-manager/Dockerfile" security-logging-manager "$image_archive" || return 1
	deploy.containerizedGoService.installProfile "$LITE_NAS_SECURITY_LOGGING_MANAGER_PROFILE" || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_SECURITY_LOGGING_MANAGER_BINARY_TARGET" || return 1
	if [ "$should_start" = "1" ]; then
		deploy.securityLoggingManager.enableAndStart || return 1
		return 0
	fi
	log.info "Skipping security-logging-manager enable/start."
}
