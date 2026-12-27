#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly LITE_NAS_INTEGRITY_SERVICE_NAME="${LITE_NAS_INTEGRITY_SERVICE_NAME:-lite-nas-integrity}"
readonly LITE_NAS_INTEGRITY_RUNTIME_USER="${LITE_NAS_INTEGRITY_RUNTIME_USER:-lite-nas-integrity}"
readonly LITE_NAS_INTEGRITY_RUNTIME_GROUP="${LITE_NAS_INTEGRITY_RUNTIME_GROUP:-$LITE_NAS_INTEGRITY_RUNTIME_USER}"
readonly LITE_NAS_INTEGRITY_TRANSPORT_CERT_USER="${LITE_NAS_INTEGRITY_TRANSPORT_CERT_USER:-lite-nas-integrity}"
readonly LITE_NAS_INTEGRITY_IDENTITY_CERT_USER="${LITE_NAS_INTEGRITY_IDENTITY_CERT_USER:-lite-nas-integrity}"
readonly LITE_NAS_INTEGRITY_CONFIG_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly LITE_NAS_INTEGRITY_SECURITY_GROUP="${LITE_NAS_SECURITY_GROUP:-lite-nas-security}"
readonly LITE_NAS_INTEGRITY_BINARY_TARGET="${LITE_NAS_INTEGRITY_BINARY_TARGET:-/usr/libexec/lite-nas/litenas-integrity}"
readonly LITE_NAS_INTEGRITY_IMAGE="${LITE_NAS_INTEGRITY_IMAGE:-lite-nas/litenas-integrity:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_INTEGRITY_IMAGE_ARCHIVE="${LITE_NAS_INTEGRITY_IMAGE_ARCHIVE:-}"
readonly LITE_NAS_INTEGRITY_PROFILE="${LITE_NAS_INTEGRITY_PROFILE:-lite-nas-litenas-integrity-container}"
readonly LITE_NAS_INTEGRITY_ENV_FILE="${LITE_NAS_INTEGRITY_ENV_FILE:-/etc/lite-nas/litenas-integrity.env}"
readonly LITE_NAS_INTEGRITY_CONFIG_DIR="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
readonly LITE_NAS_INTEGRITY_CONFIG_SOURCE="${LITE_NAS_INTEGRITY_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/litenas-integrity.conf}"
readonly LITE_NAS_INTEGRITY_CONFIG_TARGET="${LITE_NAS_INTEGRITY_CONFIG_TARGET:-$LITE_NAS_INTEGRITY_CONFIG_DIR/litenas-integrity.conf}"
readonly LITE_NAS_INTEGRITY_UNIT_TEMPLATE="${LITE_NAS_INTEGRITY_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-integrity.service}"
readonly LITE_NAS_INTEGRITY_UNIT_TARGET="${LITE_NAS_INTEGRITY_UNIT_TARGET:-/etc/systemd/system/lite-nas-integrity.service}"
readonly LITE_NAS_INTEGRITY_LOG_DIR="${LITE_NAS_INTEGRITY_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_INTEGRITY_LOG_FILE="${LITE_NAS_INTEGRITY_LOG_FILE:-$LITE_NAS_INTEGRITY_LOG_DIR/lite-nas-integrity.log}"

deploy.liteNASIntegrity.requireTools() {
	local tool
	local tools=(
		chmod
		chown
		getent
		groupadd
		id
		install
		systemctl
		useradd
		usermod
	)

	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required system tooling and retry."
	done
	deploy.containerizedGoService.requireTools
}

deploy.liteNASIntegrity.ensureGroup() {
	local group_name="$1"
	if getent group "$group_name" >/dev/null 2>&1; then
		return 0
	fi

	log.info "Creating system group: $group_name"
	groupadd --system "$group_name"
}

deploy.liteNASIntegrity.ensureRuntimeUser() {
	deploy.liteNASIntegrity.ensureGroup "$LITE_NAS_INTEGRITY_CONFIG_GROUP"
	deploy.liteNASIntegrity.ensureGroup "$LITE_NAS_INTEGRITY_RUNTIME_GROUP"
	deploy.liteNASIntegrity.ensureGroup "$LITE_NAS_INTEGRITY_TRANSPORT_CERT_USER"
	deploy.liteNASIntegrity.ensureGroup "$LITE_NAS_INTEGRITY_SECURITY_GROUP"

	if ! id "$LITE_NAS_INTEGRITY_RUNTIME_USER" >/dev/null 2>&1; then
		log.info "Creating system user: $LITE_NAS_INTEGRITY_RUNTIME_USER"
		useradd \
			--system \
			--no-create-home \
			--home-dir /nonexistent \
			--shell /usr/sbin/nologin \
			--gid "$LITE_NAS_INTEGRITY_RUNTIME_GROUP" \
			--groups "$LITE_NAS_INTEGRITY_CONFIG_GROUP,$LITE_NAS_INTEGRITY_TRANSPORT_CERT_USER,$LITE_NAS_INTEGRITY_SECURITY_GROUP" \
			"$LITE_NAS_INTEGRITY_RUNTIME_USER"
		return 0
	fi

	log.info "Updating system user groups: $LITE_NAS_INTEGRITY_RUNTIME_USER"
	usermod \
		--gid "$LITE_NAS_INTEGRITY_RUNTIME_GROUP" \
		--append \
		--groups "$LITE_NAS_INTEGRITY_CONFIG_GROUP,$LITE_NAS_INTEGRITY_TRANSPORT_CERT_USER,$LITE_NAS_INTEGRITY_SECURITY_GROUP" \
		"$LITE_NAS_INTEGRITY_RUNTIME_USER"
}

deploy.liteNASIntegrity.installConfig() {
	if [ ! -f "$LITE_NAS_INTEGRITY_CONFIG_SOURCE" ]; then
		log.error "Missing litenas-integrity config source: $LITE_NAS_INTEGRITY_CONFIG_SOURCE"
		exit 1
	fi

	install -d -m 0711 -o root -g "$LITE_NAS_INTEGRITY_CONFIG_GROUP" "$LITE_NAS_INTEGRITY_CONFIG_DIR"
	deploy.installMergedConfig "$LITE_NAS_INTEGRITY_CONFIG_SOURCE" "$LITE_NAS_INTEGRITY_CONFIG_TARGET" "$LITE_NAS_INTEGRITY_RUNTIME_USER" "$LITE_NAS_INTEGRITY_CONFIG_GROUP" || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_INTEGRITY_CONFIG_TARGET" messaging url \
		tls://lite-nas-nats-security:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_INTEGRITY_CONFIG_TARGET" AIDE host_prefix \
		/mnt/host / || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_INTEGRITY_CONFIG_TARGET" logging file_path \
		/var/log/lite-nas-integrity.log /var/log/lite-nas/lite-nas-integrity.log || return 1
}

deploy.liteNASIntegrity.installLogTarget() {
	deploy.containerizedGoService.prepareLogTarget \
		"$LITE_NAS_INTEGRITY_RUNTIME_USER" \
		"$LITE_NAS_INTEGRITY_RUNTIME_GROUP" \
		"$LITE_NAS_INTEGRITY_LOG_DIR" \
		"$LITE_NAS_INTEGRITY_LOG_FILE" || return 1
}

# Generate the host identity and supplementary GIDs used by the Integrity container.
deploy.liteNASIntegrity.installEnvironment() {
	deploy.containerizedGoService.installEnvironment \
		"$LITE_NAS_INTEGRITY_RUNTIME_USER" \
		"$LITE_NAS_INTEGRITY_RUNTIME_GROUP" \
		"$LITE_NAS_INTEGRITY_ENV_FILE" LITENAS_INTEGRITY \
		"$LITE_NAS_INTEGRITY_IMAGE" \
		"$LITE_NAS_INTEGRITY_CONFIG_GROUP" \
		"$LITE_NAS_INTEGRITY_SECURITY_GROUP"
}

# Grant the integrity service path traversal so it can stat root-owned AIDE
# databases without being able to list the protected database directory.
deploy.liteNASIntegrity.ensureAideMetadataAccess() {
	install -d -m 0710 -o root -g "$LITE_NAS_INTEGRITY_RUNTIME_GROUP" /var/lib/aide
}

# AIDE is the integrity engine used by LiteNAS. Disable the Debian package's
# independent scheduled check so only lite-nas-integrity runs AIDE checks.
deploy.liteNASIntegrity.disableStandaloneAideChecks() {
	local unit
	local units=(dailyaidecheck.timer dailyaidecheck.service aidecheck.timer aidecheck.service)
	local present_units=()

	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" = 1 ]; then
		return 0
	fi
	for unit in "${units[@]}"; do
		if systemctl cat "$unit" >/dev/null 2>&1; then
			present_units+=("$unit")
		fi
	done

	if [ "${#present_units[@]}" -eq 0 ]; then
		return 0
	fi

	systemctl disable --now "${present_units[@]}"
}

deploy.liteNASIntegrity.installUnitFile() {
	if [ ! -f "$LITE_NAS_INTEGRITY_UNIT_TEMPLATE" ]; then
		log.error "Missing litenas-integrity systemd unit template: $LITE_NAS_INTEGRITY_UNIT_TEMPLATE"
		exit 1
	fi

	deploy.containerizedGoService.installResourceSlice integrity "${LITE_NAS_INTEGRITY_UNIT_TARGET%/*}" || return 1
	install -D -m 0644 "$LITE_NAS_INTEGRITY_UNIT_TEMPLATE" "$LITE_NAS_INTEGRITY_UNIT_TARGET"
}

deploy.liteNASIntegrity.ensureCertificates() {
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing --user "$LITE_NAS_INTEGRITY_TRANSPORT_CERT_USER"
	LITE_NAS_INTEGRITY_IDENTITY_USER="$LITE_NAS_INTEGRITY_IDENTITY_CERT_USER" \
		"$LITE_NAS_REPO_ROOT/scripts/rotate-auth-token-certificates.sh" --if-missing
}

deploy.liteNASIntegrity.enableAndStart() {
	deploy.enableAndRefreshService "$LITE_NAS_INTEGRITY_SERVICE_NAME.service"
}

deploy.liteNASIntegrity.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-$LITE_NAS_INTEGRITY_IMAGE_ARCHIVE}"

	deploy.liteNASIntegrity.requireTools || return 1
	deploy.liteNASIntegrity.ensureRuntimeUser
	deploy.liteNASIntegrity.ensureCertificates
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] &&
		deploy.hasUsableSystemd &&
		systemctl cat "$LITE_NAS_INTEGRITY_SERVICE_NAME.service" >/dev/null 2>&1; then
		systemctl stop "$LITE_NAS_INTEGRITY_SERVICE_NAME.service" || return 1
	fi
	deploy.liteNASIntegrity.installConfig || return 1
	deploy.liteNASIntegrity.installLogTarget || return 1
	deploy.liteNASIntegrity.installEnvironment || return 1
	deploy.containerizedGoService.installImage "$source_binary" "$LITE_NAS_INTEGRITY_IMAGE" \
		"$LITE_NAS_REPO_ROOT/docker/litenas-integrity/Dockerfile" litenas-integrity "$image_archive" || return 1
	deploy.containerizedGoService.removeLegacyProfile \
		/etc/apparmor.d/usr.libexec.lite-nas.litenas-integrity \
		usr.libexec.lite-nas.litenas-integrity || return 1
	deploy.containerizedGoService.removeHostFile /etc/sudoers.d/lite-nas-integrity || return 1
	deploy.containerizedGoService.installProfile "$LITE_NAS_INTEGRITY_PROFILE" || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_INTEGRITY_BINARY_TARGET" || return 1
	deploy.liteNASIntegrity.ensureAideMetadataAccess || return 1
	deploy.liteNASIntegrity.installUnitFile || return 1
	deploy.liteNASIntegrity.disableStandaloneAideChecks || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn \
		"$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/litenas-integrity.json" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
		deploy.liteNASIntegrity.enableAndStart
		return 0
	fi

	log.info "Skipping litenas-integrity enable/start."
}
