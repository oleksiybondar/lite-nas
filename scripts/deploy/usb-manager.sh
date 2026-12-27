#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly USB_MANAGER_RUNTIME_USER="${USB_MANAGER_RUNTIME_USER:-lite-nas-usb-manager}"
readonly USB_MANAGER_RUNTIME_GROUP="${USB_MANAGER_RUNTIME_GROUP:-$USB_MANAGER_RUNTIME_USER}"
readonly USB_MANAGER_ACCESS_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly USB_MANAGER_IMAGE="${USB_MANAGER_IMAGE:-lite-nas/usb-manager:$(packageVersion.serviceImageTag)}"
readonly USB_MANAGER_IMAGE_ARCHIVE="${USB_MANAGER_IMAGE_ARCHIVE:-}"
readonly USB_MANAGER_PROFILE="${USB_MANAGER_PROFILE:-lite-nas-usb-manager-container}"
readonly USB_MANAGER_ENV_FILE="${USB_MANAGER_ENV_FILE:-/etc/lite-nas/usb-manager.env}"
readonly USB_MANAGER_CONFIG_SOURCE="${USB_MANAGER_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/usb-manager.conf}"
readonly USB_MANAGER_CONFIG_TARGET="${USB_MANAGER_CONFIG_TARGET:-/etc/lite-nas/usb-manager.conf}"
readonly USB_MANAGER_UNIT_TEMPLATE="${USB_MANAGER_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-usb-manager.service}"
readonly USB_MANAGER_UNIT_TARGET="${USB_MANAGER_UNIT_TARGET:-/etc/systemd/system/lite-nas-usb-manager.service}"
readonly USB_MANAGER_LOG_DIR="${USB_MANAGER_LOG_DIR:-/var/log/lite-nas}"
readonly USB_MANAGER_LOG_FILE="${USB_MANAGER_LOG_FILE:-$USB_MANAGER_LOG_DIR/usb-manager.log}"

# Verify tools used to build/load the image and install its host policy.
deploy.usbManager.requireTools() {
	local tool
	for tool in getent groupadd id install systemctl useradd usermod; do
		log.requireCommand "$tool" "Install the required system tooling and retry." || return 1
	done
	deploy.containerizedGoService.requireTools
}

# Preserve the dedicated host identity required for socket, certificate, and log ACLs.
deploy.usbManager.ensureRuntimeUser() {
	if ! getent group "$USB_MANAGER_ACCESS_GROUP" >/dev/null 2>&1; then
		groupadd --system "$USB_MANAGER_ACCESS_GROUP" || return 1
	fi
	if ! getent group "$USB_MANAGER_RUNTIME_GROUP" >/dev/null 2>&1; then
		groupadd --system "$USB_MANAGER_RUNTIME_GROUP" || return 1
	fi
	if ! id "$USB_MANAGER_RUNTIME_USER" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent \
			--shell /usr/sbin/nologin --gid "$USB_MANAGER_RUNTIME_GROUP" \
			--groups "$USB_MANAGER_ACCESS_GROUP" "$USB_MANAGER_RUNTIME_USER" || return 1
	else
		usermod --gid "$USB_MANAGER_RUNTIME_GROUP" --append \
			--groups "$USB_MANAGER_ACCESS_GROUP" "$USB_MANAGER_RUNTIME_USER" || return 1
	fi
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" \
		--if-missing --user "$USB_MANAGER_RUNTIME_USER" || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-auth-token-certificates.sh" --if-missing
}

# Merge local USB Manager settings and enforce the container's mounted log path.
deploy.usbManager.installConfig() {
	install -d -m 0711 -o root -g "$USB_MANAGER_ACCESS_GROUP" /etc/lite-nas || return 1
	deploy.installMergedConfig "$USB_MANAGER_CONFIG_SOURCE" "$USB_MANAGER_CONFIG_TARGET" \
		"$USB_MANAGER_RUNTIME_USER" "$USB_MANAGER_ACCESS_GROUP" || return 1
	deploy.containerizedGoService.setConfigValue "$USB_MANAGER_CONFIG_TARGET" messaging url \
		tls://lite-nas-nats-security:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$USB_MANAGER_CONFIG_TARGET" logging file_path \
		/var/log/usb-manager.log /var/log/lite-nas/usb-manager.log
}

# Install the USB Manager image and confinement while leaving host USBGuard installed.
deploy.usbManager.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-$USB_MANAGER_IMAGE_ARCHIVE}"
	local unit

	deploy.usbManager.requireTools || return 1
	deploy.usbManager.ensureRuntimeUser || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] &&
		deploy.hasUsableSystemd &&
		systemctl cat lite-nas-usb-manager.service >/dev/null 2>&1; then
		systemctl stop lite-nas-usb-manager.service || return 1
	fi
	deploy.usbManager.installConfig || return 1
	deploy.containerizedGoService.prepareLogTarget \
		"$USB_MANAGER_RUNTIME_USER" "$USB_MANAGER_RUNTIME_GROUP" \
		"$USB_MANAGER_LOG_DIR" "$USB_MANAGER_LOG_FILE" || return 1
	deploy.containerizedGoService.installEnvironment \
		"$USB_MANAGER_RUNTIME_USER" "$USB_MANAGER_RUNTIME_GROUP" \
		"$USB_MANAGER_ENV_FILE" USB_MANAGER "$USB_MANAGER_IMAGE" \
		"$USB_MANAGER_ACCESS_GROUP" || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$USB_MANAGER_IMAGE" \
		"$LITE_NAS_REPO_ROOT/docker/usb-manager/Dockerfile" usb-manager "$image_archive" || return 1
	deploy.containerizedGoService.removeLegacyProfile \
		/etc/apparmor.d/usr.libexec.lite-nas.usb-manager \
		usr.libexec.lite-nas.usb-manager || return 1
	deploy.containerizedGoService.removeHostFile /etc/sudoers.d/lite-nas-usb-manager || return 1
	deploy.containerizedGoService.installProfile "$USB_MANAGER_PROFILE" || return 1
	if [ -n "$source_binary" ]; then
		deploy.installExecutable "$source_binary" /usr/libexec/lite-nas/usb-manager-host || return 1
	fi
	if [ ! -x /usr/libexec/lite-nas/usb-manager-host ]; then
		log.error "USB Manager host command helper is missing."
		return 1
	fi
	deploy.containerizedGoService.installProfile lite-nas-usb-manager-command || return 1
	for unit in lite-nas-usb-manager-command.socket lite-nas-usb-manager-command@.service; do
		install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/$unit" "${USB_MANAGER_UNIT_TARGET%/*}/$unit" || return 1
	done
	deploy.containerizedGoService.installResourceSlice usb-manager "${USB_MANAGER_UNIT_TARGET%/*}" || return 1
	install -D -m 0644 "$USB_MANAGER_UNIT_TEMPLATE" "$USB_MANAGER_UNIT_TARGET" || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn \
		"$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/usb-manager.json" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
		deploy.enableAndRefreshService lite-nas-usb-manager.service
		return $?
	fi
	log.info "Skipping usb-manager enable/start."
}
