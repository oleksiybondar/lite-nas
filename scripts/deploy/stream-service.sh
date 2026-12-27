#!/usr/bin/env bash

if [ -n "${LITE_NAS_DEPLOY_STREAM_SERVICE_LOADED:-}" ]; then
	return 0
fi
readonly LITE_NAS_DEPLOY_STREAM_SERVICE_LOADED=1

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly LITE_NAS_STREAM_SERVICE_USER="${LITE_NAS_STREAM_SERVICE_USER:-lite-nas-stream-service}"
readonly LITE_NAS_STREAM_SERVICE_READ_GROUP="${LITE_NAS_STREAM_SERVICE_READ_GROUP:-lite-nas-fs-rd}"
readonly LITE_NAS_STREAM_SERVICE_BINARY_TARGET="${LITE_NAS_STREAM_SERVICE_BINARY_TARGET:-/usr/libexec/lite-nas/stream-service}"
readonly LITE_NAS_STREAM_SERVICE_CONFIG_SOURCE="${LITE_NAS_STREAM_SERVICE_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/stream-service.conf}"
readonly LITE_NAS_STREAM_SERVICE_UNIT_SOURCE="${LITE_NAS_STREAM_SERVICE_UNIT_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-stream-service.service}"
readonly LITE_NAS_STREAM_SERVICE_SUDOERS_SOURCE="${LITE_NAS_STREAM_SERVICE_SUDOERS_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/sudoers.d/lite-nas-stream-service-read}"
readonly LITE_NAS_STREAM_SERVICE_ENV_FILE="${LITE_NAS_STREAM_SERVICE_ENV_FILE:-/etc/lite-nas/stream-service.env}"
readonly LITE_NAS_STREAM_SERVICE_LOG_DIR="${LITE_NAS_STREAM_SERVICE_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_STREAM_SERVICE_LOG_FILE="${LITE_NAS_STREAM_SERVICE_LOG_FILE:-$LITE_NAS_STREAM_SERVICE_LOG_DIR/stream-service.log}"
readonly LITE_NAS_STREAM_SERVICE_IMAGE="${LITE_NAS_STREAM_SERVICE_IMAGE:-lite-nas/stream-service:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_STREAM_SERVICE_PROFILE="lite-nas-stream-service"

deploy.streamService.requireTools() {
	local tool
	for tool in docker find findmnt getent groupadd id install setfacl systemctl useradd usermod visudo; do
		log.requireCommand "$tool" "Install Docker, AppArmor, and ACL tooling." || return 1
	done
	deploy.containerizedGoService.requireTools
}

# This group only grants read/traverse permission; File Service still checks RBAC per request.
deploy.streamService.provisionReadACL() {
	local root mount_options
	local roots=(/home)
	while IFS= read -r root; do
		case "$root" in
		/bin | /bin/* | /boot | /boot/* | /dev | /dev/* | /etc | /etc/* | /lib | /lib/* | /lib64 | /lib64/* | /proc | /proc/* | /root | /root/* | /run | /run/* | /sbin | /sbin/* | /snap | /snap/* | /sys | /sys/* | /usr | /usr/* | /var | /var/*)
			continue
			;;
		/*) roots+=("$root") ;;
		*)
			log.error "Invalid ZFS mountpoint: $root"
			return 1
			;;
		esac
	done < <(findmnt -rn -t zfs -o TARGET)
	for root in "${roots[@]}"; do
		if [ ! -d "$root" ] || [ "$root" = / ]; then
			continue
		fi
		if ! mount_options="$(findmnt -rn -T "$root" -o OPTIONS)"; then
			log.warn "Could not inspect mount options for $root; continuing without its read ACL."
			continue
		fi
		if [[ ",$mount_options," == *,noacl,* ]]; then
			log.warn "Skipping read ACL provisioning on $root: ACLs are disabled."
			continue
		fi
		if ! find "$root" -xdev -type d -exec setfacl -m \
			"g:$LITE_NAS_STREAM_SERVICE_READ_GROUP:rx,d:g:$LITE_NAS_STREAM_SERVICE_READ_GROUP:rx" {} +; then
			log.warn "Could not provision every directory read ACL under $root; continuing deployment."
		fi
		if ! find "$root" -xdev -type f -exec setfacl -m "g:$LITE_NAS_STREAM_SERVICE_READ_GROUP:r" {} +; then
			log.warn "Could not provision every file read ACL under $root; continuing deployment."
		fi
	done
}

deploy.streamService.ensureUser() {
	deploy.ensureSystemGroup lite-nas "LiteNAS configuration group"
	deploy.ensureSystemGroup "$LITE_NAS_STREAM_SERVICE_USER" "stream service group"
	deploy.ensureSystemGroup "$LITE_NAS_STREAM_SERVICE_READ_GROUP" "storage read group"
	if ! id "$LITE_NAS_STREAM_SERVICE_USER" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent \
			--shell /usr/sbin/nologin --gid "$LITE_NAS_STREAM_SERVICE_USER" \
			--groups "lite-nas,$LITE_NAS_STREAM_SERVICE_READ_GROUP" \
			"$LITE_NAS_STREAM_SERVICE_USER"
	else
		usermod --append --groups "lite-nas,$LITE_NAS_STREAM_SERVICE_READ_GROUP" \
			"$LITE_NAS_STREAM_SERVICE_USER"
	fi
}

deploy.streamService.installConfig() {
	deploy.installMergedConfig "$LITE_NAS_STREAM_SERVICE_CONFIG_SOURCE" /etc/lite-nas/stream-service.conf \
		"$LITE_NAS_STREAM_SERVICE_USER" lite-nas || return 1
	deploy.containerizedGoService.setConfigValue /etc/lite-nas/stream-service.conf http address 172.30.83.6:8083 127.0.0.1:8083 || return 1
	deploy.containerizedGoService.setConfigValue /etc/lite-nas/stream-service.conf messaging url tls://lite-nas-nats-operational:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue /etc/lite-nas/stream-service.conf \
		filesystem host_prefix /mnt/host / || return 1
	deploy.containerizedGoService.setConfigValue /etc/lite-nas/stream-service.conf \
		logging file_path /var/log/stream-service.log /var/log/lite-nas/stream-service.log
}

deploy.streamService.installSudoers() {
	deploy.validateSudoersDropIn "$LITE_NAS_STREAM_SERVICE_SUDOERS_SOURCE" || return 1
	install -D -m 0440 -o root -g root "$LITE_NAS_STREAM_SERVICE_SUDOERS_SOURCE" \
		/etc/sudoers.d/lite-nas-stream-service-read
}

deploy.streamService.installLogTarget() {
	deploy.containerizedGoService.prepareLogTarget \
		"$LITE_NAS_STREAM_SERVICE_USER" "$LITE_NAS_STREAM_SERVICE_USER" \
		"$LITE_NAS_STREAM_SERVICE_LOG_DIR" "$LITE_NAS_STREAM_SERVICE_LOG_FILE"
}

deploy.streamService.installEnvironment() {
	deploy.containerizedGoService.installEnvironment \
		"$LITE_NAS_STREAM_SERVICE_USER" "$LITE_NAS_STREAM_SERVICE_USER" \
		"$LITE_NAS_STREAM_SERVICE_ENV_FILE" STREAM_SERVICE \
		"$LITE_NAS_STREAM_SERVICE_IMAGE" lite-nas "$LITE_NAS_STREAM_SERVICE_READ_GROUP"
}

deploy.streamService.installUnitFile() {
	deploy.containerizedGoService.installResourceSlice stream-service /etc/systemd/system || return 1
	install -D -m 0644 "$LITE_NAS_STREAM_SERVICE_UNIT_SOURCE" \
		/etc/systemd/system/lite-nas-stream-service.service
}

deploy.streamService.ensureCertificates() {
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" \
		--if-missing --user "$LITE_NAS_STREAM_SERVICE_USER"
}

deploy.streamService.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_STREAM_SERVICE_IMAGE_ARCHIVE:-}}"
	deploy.streamService.requireTools || return 1
	deploy.streamService.ensureUser || return 1
	deploy.streamService.ensureCertificates || return 1
	deploy.streamService.provisionReadACL || return 1
	deploy.streamService.installConfig || return 1
	deploy.streamService.installSudoers || return 1
	deploy.streamService.installLogTarget || return 1
	deploy.streamService.installEnvironment || return 1
	deploy.streamService.installUnitFile || return 1
	deploy.containerizedGoService.installImage "$source_binary" \
		"$LITE_NAS_STREAM_SERVICE_IMAGE" "$LITE_NAS_REPO_ROOT/docker/stream-service/Dockerfile" \
		stream-service "$image_archive" || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] &&
		deploy.hasUsableSystemd &&
		systemctl cat lite-nas-stream-service.service >/dev/null 2>&1; then
		systemctl stop lite-nas-stream-service.service || return 1
	fi
	deploy.containerizedGoService.removeLegacyProfile \
		/etc/apparmor.d/usr.libexec.lite-nas.stream-service /usr/libexec/lite-nas/stream-service || return 1
	deploy.containerizedGoService.installProfile "$LITE_NAS_STREAM_SERVICE_PROFILE" || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_STREAM_SERVICE_BINARY_TARGET" || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn \
		"$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/stream-service.json" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
		deploy.enableAndRefreshService lite-nas-stream-service.service || return 1
		return 0
	fi
	log.info "Skipping stream-service enable/start."
}
