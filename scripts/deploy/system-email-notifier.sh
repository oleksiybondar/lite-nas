#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_SERVICE_NAME="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_SERVICE_NAME:-lite-nas-system-email-notifier}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_USER="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_USER:-lite-nas-sys-email-notifier}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_GROUP="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_GROUP:-$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_USER}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_ACCESS_GROUP="${LITE_NAS_OPERATOR_GROUP:-lite-nas-operator}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_BINARY_TARGET="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_BINARY_TARGET:-/usr/libexec/lite-nas/system-email-notifier}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_DIR="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_SOURCE="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/system-email-notifier.conf}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_TARGET="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_TARGET:-$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_DIR/system-email-notifier.conf}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_TEMPLATES_SOURCE_DIR="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_TEMPLATES_SOURCE_DIR:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/system-email-notifier}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_TEMPLATES_TARGET_DIR="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_TEMPLATES_TARGET_DIR:-$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_DIR/system-email-notifier}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_UNIT_TEMPLATE="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-system-email-notifier.service}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_UNIT_TARGET="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_UNIT_TARGET:-/etc/systemd/system/lite-nas-system-email-notifier.service}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_LOG_DIR="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_LOG_FILE="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_LOG_FILE:-$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_LOG_DIR/system-email-notifier.log}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_OLD_CONTAINER_LOG_FILE="/var/log/container-logs/lite-nas-system-email-notifier/system-email-notifier.log"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_ENV_FILE="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_ENV_FILE:-/etc/lite-nas/system-email-notifier.env}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_IMAGE="${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_IMAGE:-lite-nas/system-email-notifier:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_SYSTEM_EMAIL_NOTIFIER_PROFILE="usr.libexec.lite-nas.system-email-notifier"

deploy.systemEmailNotifier.requireTools() {
	local tool
	local tools=(find getent groupadd install chmod chown realpath systemctl useradd usermod id)
	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required system tooling and retry."
	done
}

deploy.systemEmailNotifier.ensureGroup() {
	local group_name="$1"
	if getent group "$group_name" >/dev/null 2>&1; then
		return 0
	fi
	groupadd --system "$group_name"
}

deploy.systemEmailNotifier.ensureRuntimeUser() {
	deploy.systemEmailNotifier.ensureGroup "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_GROUP"
	deploy.systemEmailNotifier.ensureGroup "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_GROUP"
	deploy.systemEmailNotifier.ensureGroup "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_ACCESS_GROUP"
	if ! id "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_USER" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin \
			--gid "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_GROUP" \
			--groups "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_GROUP,$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_ACCESS_GROUP" \
			"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_USER"
		return 0
	fi

	usermod \
		--gid "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_GROUP" \
		--append \
		--groups "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_GROUP,$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_ACCESS_GROUP" \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_USER"
}

deploy.systemEmailNotifier.installBinary() {
	local source_binary="$1"
	local target_dir
	if [ ! -f "$source_binary" ]; then
		log.error "Missing system-email-notifier binary: $source_binary"
		exit 1
	fi
	target_dir="$(dirname "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_BINARY_TARGET")"
	install -d -m 0755 "$target_dir"
	if [ "$(realpath "$source_binary")" = "$(realpath -m "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_BINARY_TARGET")" ]; then
		chmod 0755 "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_BINARY_TARGET"
		return 0
	fi
	install -m 0755 "$source_binary" "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_BINARY_TARGET"
}

deploy.systemEmailNotifier.installConfig() {
	if [ ! -f "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_SOURCE" ]; then
		log.error "Missing system-email-notifier config source: $LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_SOURCE"
		exit 1
	fi
	install -d -m 0711 -o root -g "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_GROUP" "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_DIR"
	deploy.installMergedConfig "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_SOURCE" "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_TARGET" "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_USER" "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_GROUP" || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_TARGET" messaging url \
		tls://lite-nas-nats-operational:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_TARGET" smtp host \
		172.30.79.1 127.0.0.1 || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_TARGET" logging file_path \
		/var/log/system-email-notifier.log /var/log/lite-nas/system-email-notifier.log || return 1
}

deploy.systemEmailNotifier.installTemplates() {
	if [ ! -d "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_TEMPLATES_SOURCE_DIR" ]; then
		log.error "Missing system-email-notifier templates source: $LITE_NAS_SYSTEM_EMAIL_NOTIFIER_TEMPLATES_SOURCE_DIR"
		exit 1
	fi

	install -d -m 0750 -o "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_USER" -g "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_GROUP" \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_TEMPLATES_TARGET_DIR"

	while IFS= read -r -d '' template_file; do
		install -m 0640 -o "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_USER" -g "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_GROUP" \
			"$template_file" \
			"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_TEMPLATES_TARGET_DIR/$(basename "$template_file")"
	done < <(find "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_TEMPLATES_SOURCE_DIR" -maxdepth 1 -type f -name '*.html' -print0)
}

deploy.systemEmailNotifier.installLogTarget() {
	deploy.containerizedGoService.prepareLogTarget \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_USER" \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_GROUP" \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_LOG_DIR" \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_LOG_FILE" \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_OLD_CONTAINER_LOG_FILE"
}

deploy.systemEmailNotifier.installEnvironment() {
	deploy.containerizedGoService.installEnvironment \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_USER" \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_RUNTIME_GROUP" \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_ENV_FILE" SYSTEM_EMAIL_NOTIFIER \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_IMAGE" \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_CONFIG_GROUP" \
		"$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_ACCESS_GROUP"
}

deploy.systemEmailNotifier.installUnitFile() {
	if [ ! -f "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_UNIT_TEMPLATE" ]; then
		log.error "Missing system-email-notifier systemd unit template: $LITE_NAS_SYSTEM_EMAIL_NOTIFIER_UNIT_TEMPLATE"
		exit 1
	fi
	deploy.containerizedGoService.installResourceSlice system-email-notifier "${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_UNIT_TARGET%/*}" || return 1
	install -D -m 0644 "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_UNIT_TEMPLATE" "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_UNIT_TARGET"
}

deploy.systemEmailNotifier.enableAndStart() {
	deploy.enableAndRefreshService "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_SERVICE_NAME.service"
}

deploy.systemEmailNotifier.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_SYSTEM_EMAIL_NOTIFIER_IMAGE_ARCHIVE:-}}"

	deploy.containerizedGoService.requireTools || return 1
	deploy.systemEmailNotifier.ensureRuntimeUser || return 1
	deploy.systemEmailNotifier.installConfig || return 1
	deploy.systemEmailNotifier.installTemplates || return 1
	deploy.systemEmailNotifier.installLogTarget || return 1
	deploy.systemEmailNotifier.installEnvironment || return 1
	deploy.systemEmailNotifier.installUnitFile || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_IMAGE" \
		"$LITE_NAS_REPO_ROOT/docker/system-email-notifier/Dockerfile" system-email-notifier "$image_archive" || return 1
	deploy.containerizedGoService.installProfile "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_PROFILE" || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_SYSTEM_EMAIL_NOTIFIER_BINARY_TARGET" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.systemEmailNotifier.enableAndStart || return 1
		return 0
	fi

	log.info "Skipping system-email-notifier enable/start."
}
