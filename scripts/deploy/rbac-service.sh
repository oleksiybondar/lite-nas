#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly LITE_NAS_RBAC_SERVICE_NAME="${LITE_NAS_RBAC_SERVICE_NAME:-lite-nas-rbac}"
readonly LITE_NAS_RBAC_RUNTIME_USER="${LITE_NAS_RBAC_RUNTIME_USER:-lite-nas-rbac}"
readonly LITE_NAS_RBAC_RUNTIME_GROUP="${LITE_NAS_RBAC_RUNTIME_GROUP:-$LITE_NAS_RBAC_RUNTIME_USER}"
readonly LITE_NAS_RBAC_READ_GROUP="lite-nas-fs-rd"
readonly LITE_NAS_RBAC_CERT_USER="${LITE_NAS_RBAC_CERT_USER:-lite-nas-rbac-service}"
readonly LITE_NAS_RBAC_CERT_GROUP="$LITE_NAS_RBAC_CERT_USER"
readonly LITE_NAS_RBAC_CONFIG_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly LITE_NAS_RBAC_BINARY_TARGET="${LITE_NAS_RBAC_BINARY_TARGET:-/usr/libexec/lite-nas/rbac-service}"
readonly LITE_NAS_RBAC_CONFIG_DIR="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
readonly LITE_NAS_RBAC_CONFIG_SOURCE="${LITE_NAS_RBAC_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/rbac-service.conf}"
readonly LITE_NAS_RBAC_CONFIG_TARGET="${LITE_NAS_RBAC_CONFIG_TARGET:-$LITE_NAS_RBAC_CONFIG_DIR/rbac-service.conf}"
readonly LITE_NAS_RBAC_UNIT_TEMPLATE="${LITE_NAS_RBAC_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-rbac.service}"
readonly LITE_NAS_RBAC_UNIT_TARGET="${LITE_NAS_RBAC_UNIT_TARGET:-/etc/systemd/system/lite-nas-rbac.service}"
readonly LITE_NAS_RBAC_SUDOERS_TEMPLATE="${LITE_NAS_RBAC_SUDOERS_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/sudoers.d/lite-nas-rbac}"
readonly LITE_NAS_RBAC_SUDOERS_TARGET="${LITE_NAS_RBAC_SUDOERS_TARGET:-/etc/sudoers.d/lite-nas-rbac}"
readonly LITE_NAS_RBAC_LOG_DIR="${LITE_NAS_RBAC_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_RBAC_LOG_FILE="${LITE_NAS_RBAC_LOG_FILE:-$LITE_NAS_RBAC_LOG_DIR/rbac-service.log}"
readonly LITE_NAS_RBAC_ENV_FILE="${LITE_NAS_RBAC_ENV_FILE:-/etc/lite-nas/rbac-service.env}"
readonly LITE_NAS_RBAC_IMAGE="${LITE_NAS_RBAC_IMAGE:-lite-nas/rbac-service:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_RBAC_PROFILE="usr.libexec.lite-nas.rbac-service"

deploy.rbacService.usage() {
	cat <<'MSG'
Usage: scripts/deploy-rbac-service.sh [options]

Options:
  --binary PATH       Use an existing binary to build the service image.
  --no-start          Install files but do not enable or start the service.
  --skip-bootstrap    Install files without running LiteNAS bootstrap first.
  -h, --help          Show this help.
MSG
}

deploy.rbacService.requireTools() {
	local tool
	local tools=(
		cat
		chmod
		chown
		getent
		groupadd
		id
		install
		realpath
		rm
		systemctl
		touch
		useradd
		usermod
		visudo
	)

	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required system tooling and retry." || return 1
	done
	deploy.containerizedGoService.requireTools
}

deploy.rbacService.ensureGroup() {
	local group_name="$1"

	if getent group "$group_name" >/dev/null 2>&1; then
		return 0
	fi

	log.info "Creating system group: $group_name"
	groupadd --system "$group_name"
}

deploy.rbacService.ensureRuntimeUser() {
	deploy.rbacService.ensureGroup "$LITE_NAS_RBAC_CONFIG_GROUP"
	deploy.rbacService.ensureGroup "$LITE_NAS_RBAC_RUNTIME_GROUP"
	deploy.rbacService.ensureGroup "$LITE_NAS_RBAC_READ_GROUP"
	deploy.rbacService.ensureGroup "$LITE_NAS_RBAC_CERT_USER"

	if ! id "$LITE_NAS_RBAC_RUNTIME_USER" >/dev/null 2>&1; then
		log.info "Creating system user: $LITE_NAS_RBAC_RUNTIME_USER"
		useradd \
			--system \
			--no-create-home \
			--home-dir /nonexistent \
			--shell /usr/sbin/nologin \
			--gid "$LITE_NAS_RBAC_RUNTIME_GROUP" \
			--groups "$LITE_NAS_RBAC_CONFIG_GROUP,$LITE_NAS_RBAC_CERT_USER,$LITE_NAS_RBAC_READ_GROUP" \
			"$LITE_NAS_RBAC_RUNTIME_USER"
		return 0
	fi

	log.info "Updating system user groups: $LITE_NAS_RBAC_RUNTIME_USER"
	usermod \
		--gid "$LITE_NAS_RBAC_RUNTIME_GROUP" \
		--append \
		--groups "$LITE_NAS_RBAC_CONFIG_GROUP,$LITE_NAS_RBAC_CERT_USER,$LITE_NAS_RBAC_READ_GROUP" \
		"$LITE_NAS_RBAC_RUNTIME_USER"
}

deploy.rbacService.installConfig() {
	if [ ! -f "$LITE_NAS_RBAC_CONFIG_SOURCE" ]; then
		log.error "Missing rbac-service config source: $LITE_NAS_RBAC_CONFIG_SOURCE"
		exit 1
	fi

	install -d -m 0711 -o root -g "$LITE_NAS_RBAC_CONFIG_GROUP" "$LITE_NAS_RBAC_CONFIG_DIR" || return 1
	deploy.installMergedConfig "$LITE_NAS_RBAC_CONFIG_SOURCE" \
		"$LITE_NAS_RBAC_CONFIG_TARGET" \
		"$LITE_NAS_RBAC_RUNTIME_USER" \
		"$LITE_NAS_RBAC_CONFIG_GROUP" || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_RBAC_CONFIG_TARGET" messaging url \
		tls://lite-nas-nats:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_RBAC_CONFIG_TARGET" \
		rbac host_prefix /mnt/host / || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_RBAC_CONFIG_TARGET" \
		logging file_path /var/log/rbac-service.log \
		/var/log/lite-nas/rbac-service.log
}

deploy.rbacService.installSudoers() {
	if [ ! -f "$LITE_NAS_RBAC_SUDOERS_TEMPLATE" ]; then
		log.error "Missing rbac sudoers template: $LITE_NAS_RBAC_SUDOERS_TEMPLATE"
		exit 1
	fi

	deploy.installSudoersTemplate "$LITE_NAS_RBAC_SUDOERS_TEMPLATE" "$LITE_NAS_RBAC_SUDOERS_TARGET"
}

deploy.rbacService.installLogTarget() {
	deploy.containerizedGoService.prepareLogTarget \
		"$LITE_NAS_RBAC_RUNTIME_USER" \
		"$LITE_NAS_RBAC_RUNTIME_GROUP" \
		"$LITE_NAS_RBAC_LOG_DIR" \
		"$LITE_NAS_RBAC_LOG_FILE"
}

deploy.rbacService.installEnvironment() {
	deploy.containerizedGoService.installEnvironment \
		"$LITE_NAS_RBAC_RUNTIME_USER" \
		"$LITE_NAS_RBAC_RUNTIME_GROUP" \
		"$LITE_NAS_RBAC_ENV_FILE" RBAC \
		"$LITE_NAS_RBAC_IMAGE" \
		"$LITE_NAS_RBAC_CONFIG_GROUP" \
		"$LITE_NAS_RBAC_READ_GROUP" \
		"$LITE_NAS_RBAC_CERT_GROUP"
}

deploy.rbacService.installUnitFile() {
	if [ ! -f "$LITE_NAS_RBAC_UNIT_TEMPLATE" ]; then
		log.error "Missing systemd unit template: $LITE_NAS_RBAC_UNIT_TEMPLATE"
		exit 1
	fi

	deploy.containerizedGoService.installResourceSlice rbac "${LITE_NAS_RBAC_UNIT_TARGET%/*}" || return 1
	install -D -m 0644 "$LITE_NAS_RBAC_UNIT_TEMPLATE" "$LITE_NAS_RBAC_UNIT_TARGET"
}

deploy.rbacService.ensureCertificates() {
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing --user "$LITE_NAS_RBAC_CERT_USER"
}

deploy.rbacService.enableAndStart() {
	deploy.enableAndRefreshService "$LITE_NAS_RBAC_SERVICE_NAME.service" || return 1
}

deploy.rbacService.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_RBAC_IMAGE_ARCHIVE:-}}"

	deploy.rbacService.ensureRuntimeUser || return 1
	deploy.rbacService.ensureCertificates || return 1
	deploy.rbacService.installConfig || return 1
	deploy.rbacService.installSudoers || return 1
	deploy.rbacService.installLogTarget || return 1
	deploy.rbacService.installEnvironment || return 1
	deploy.rbacService.installUnitFile || return 1
	deploy.containerizedGoService.installImage "$source_binary" \
		"$LITE_NAS_RBAC_IMAGE" \
		"$LITE_NAS_REPO_ROOT/docker/rbac-service/Dockerfile" \
		rbac-service "$image_archive" || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] &&
		deploy.hasUsableSystemd &&
		systemctl cat "$LITE_NAS_RBAC_SERVICE_NAME.service" >/dev/null 2>&1; then
		systemctl stop "$LITE_NAS_RBAC_SERVICE_NAME.service" || return 1
	fi
	deploy.containerizedGoService.removeLegacyProfile \
		"/etc/apparmor.d/$LITE_NAS_RBAC_PROFILE" \
		/usr/libexec/lite-nas/rbac-service || return 1
	deploy.containerizedGoService.installProfile "$LITE_NAS_RBAC_PROFILE" || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_RBAC_BINARY_TARGET" || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn \
		"$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/rbac-service.json" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.rbacService.enableAndStart || return 1
		return 0
	fi

	log.info "Skipping rbac-service enable/start."
}
