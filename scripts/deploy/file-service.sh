#!/usr/bin/env bash

if [ -n "${LITE_NAS_DEPLOY_FILE_SERVICE_LOADED:-}" ]; then
	return 0
fi
readonly LITE_NAS_DEPLOY_FILE_SERVICE_LOADED=1

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly LITE_NAS_FILE_SERVICE_USER="${LITE_NAS_FILE_SERVICE_USER:-lite-nas-file-service}"
readonly LITE_NAS_FILE_SERVICE_READ_GROUP="${LITE_NAS_FILE_SERVICE_READ_GROUP:-lite-nas-fs-rd}"
readonly LITE_NAS_FILE_SERVICE_BINARY_TARGET="${LITE_NAS_FILE_SERVICE_BINARY_TARGET:-/usr/libexec/lite-nas/file-service}"
readonly LITE_NAS_FILE_WRITER_BINARY_TARGET="${LITE_NAS_FILE_WRITER_BINARY_TARGET:-/usr/libexec/lite-nas/lite-nas-file-writer}"
readonly LITE_NAS_FILE_SERVICE_CONFIG_SOURCE="${LITE_NAS_FILE_SERVICE_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/file-service.conf}"
readonly LITE_NAS_FILE_SERVICE_UNIT_SOURCE="${LITE_NAS_FILE_SERVICE_UNIT_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-file-service.service}"
readonly LITE_NAS_FILE_SERVICE_SUDOERS_SOURCE="${LITE_NAS_FILE_SERVICE_SUDOERS_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/sudoers.d/lite-nas-file-service-commands}"
readonly LITE_NAS_FILE_SERVICE_ENV_FILE="${LITE_NAS_FILE_SERVICE_ENV_FILE:-/etc/lite-nas/file-service.env}"
readonly LITE_NAS_FILE_SERVICE_LOG_DIR="${LITE_NAS_FILE_SERVICE_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_FILE_SERVICE_LOG_FILE="${LITE_NAS_FILE_SERVICE_LOG_FILE:-$LITE_NAS_FILE_SERVICE_LOG_DIR/file-service.log}"
readonly LITE_NAS_FILE_SERVICE_IMAGE="${LITE_NAS_FILE_SERVICE_IMAGE:-lite-nas/file-service:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_FILE_SERVICE_PROFILE="lite-nas-file-service"

deploy.fileService.requireTools() {
	local tool
	for tool in docker find findmnt getent groupadd id install readlink setfacl systemctl useradd usermod visudo; do
		log.requireCommand "$tool" "Install Docker, AppArmor, and ACL tooling." || return 1
	done
	deploy.containerizedGoService.requireTools
}

# Existing and newly created storage needs the shared read group for metadata access.
deploy.fileService.provisionReadACL() {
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
			log.error "Could not inspect mount options for $root"
			return 1
		fi
		if [[ ",$mount_options," == *,noacl,* ]]; then
			log.warn "Skipping read ACL provisioning on $root: ACLs are disabled."
			continue
		fi
		find "$root" -xdev -type d -exec setfacl -m \
			"g:$LITE_NAS_FILE_SERVICE_READ_GROUP:rx,d:g:$LITE_NAS_FILE_SERVICE_READ_GROUP:rx" {} +
		find "$root" -xdev -type f -exec setfacl -m "g:$LITE_NAS_FILE_SERVICE_READ_GROUP:r" {} +
	done
}

deploy.fileService.ensureUser() {
	deploy.ensureSystemGroup lite-nas "LiteNAS configuration group"
	deploy.ensureSystemGroup "$LITE_NAS_FILE_SERVICE_USER" "file service group"
	deploy.ensureSystemGroup "$LITE_NAS_FILE_SERVICE_READ_GROUP" "storage read group"
	if ! id "$LITE_NAS_FILE_SERVICE_USER" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent \
			--shell /usr/sbin/nologin --gid "$LITE_NAS_FILE_SERVICE_USER" \
			--groups "lite-nas,$LITE_NAS_FILE_SERVICE_READ_GROUP" \
			"$LITE_NAS_FILE_SERVICE_USER"
	else
		usermod --append --groups "lite-nas,$LITE_NAS_FILE_SERVICE_READ_GROUP" \
			"$LITE_NAS_FILE_SERVICE_USER"
	fi
}

deploy.fileService.installConfig() {
	deploy.installMergedConfig "$LITE_NAS_FILE_SERVICE_CONFIG_SOURCE" /etc/lite-nas/file-service.conf \
		"$LITE_NAS_FILE_SERVICE_USER" lite-nas || return 1
	deploy.containerizedGoService.setConfigValue /etc/lite-nas/file-service.conf http address 172.30.83.5:8082 127.0.0.1:8082 || return 1
	deploy.containerizedGoService.setConfigValue /etc/lite-nas/file-service.conf messaging url tls://lite-nas-nats-operational:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue /etc/lite-nas/file-service.conf \
		filesystem host_prefix /mnt/host / || return 1
	deploy.containerizedGoService.setConfigValue /etc/lite-nas/file-service.conf \
		logging file_path /var/log/file-service.log /var/log/lite-nas/file-service.log
}

deploy.fileService.installSudoers() {
	deploy.validateSudoersDropIn "$LITE_NAS_FILE_SERVICE_SUDOERS_SOURCE" || return 1
	install -D -m 0440 -o root -g root "$LITE_NAS_FILE_SERVICE_SUDOERS_SOURCE" \
		/etc/sudoers.d/lite-nas-file-service-commands
}

deploy.fileService.installLogTarget() {
	install -d -m 0700 -o "$LITE_NAS_FILE_SERVICE_USER" -g "$LITE_NAS_FILE_SERVICE_USER" \
		/var/lib/lite-nas/file-service/uploads
	deploy.containerizedGoService.prepareLogTarget \
		"$LITE_NAS_FILE_SERVICE_USER" "$LITE_NAS_FILE_SERVICE_USER" \
		"$LITE_NAS_FILE_SERVICE_LOG_DIR" "$LITE_NAS_FILE_SERVICE_LOG_FILE" || return 1

	# Repair access for active files from deployments before the ACL was added.
	if [ "$LITE_NAS_FILE_SERVICE_LOG_DIR" = /var/log/lite-nas ]; then
		local file
		local active_logs=()
		for file in "$LITE_NAS_FILE_SERVICE_LOG_DIR"/*.log; do
			if [ -f "$file" ] && [ ! -L "$file" ]; then
				active_logs+=("$file")
			fi
		done
		deploy.containerizedGoService.grantAdminLogReads "$LITE_NAS_FILE_SERVICE_LOG_DIR" "${active_logs[@]}"
	fi
}

deploy.fileService.installEnvironment() {
	deploy.containerizedGoService.installEnvironment \
		"$LITE_NAS_FILE_SERVICE_USER" "$LITE_NAS_FILE_SERVICE_USER" \
		"$LITE_NAS_FILE_SERVICE_ENV_FILE" FILE_SERVICE \
		"$LITE_NAS_FILE_SERVICE_IMAGE" lite-nas "$LITE_NAS_FILE_SERVICE_READ_GROUP"
}

deploy.fileService.installUnitFile() {
	deploy.containerizedGoService.installResourceSlice file-service /etc/systemd/system || return 1
	install -D -m 0644 "$LITE_NAS_FILE_SERVICE_UNIT_SOURCE" \
		/etc/systemd/system/lite-nas-file-service.service
}

deploy.fileService.ensureCertificates() {
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" \
		--if-missing --user "$LITE_NAS_FILE_SERVICE_USER"
}

deploy.fileService.removeLegacyWriterLink() {
	local link=/usr/bin/lite-nas-file-writer
	if [ -L "$link" ]; then
		if [ "$(readlink -- "$link")" != "$LITE_NAS_FILE_WRITER_BINARY_TARGET" ]; then
			log.error "Refusing to remove unexpected file-writer symlink: $link"
			return 1
		fi
		rm -f -- "$link"
	elif [ -e "$link" ]; then
		log.error "Refusing to remove non-symlink file-writer command: $link"
		return 1
	fi
}

deploy.fileService.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_FILE_SERVICE_IMAGE_ARCHIVE:-}}"
	local writer_binary="${4:-}"
	deploy.fileService.requireTools || return 1
	if [ -z "$image_archive" ] && [ -z "$writer_binary" ]; then
		log.error "Missing file-writer binary for the File Service image."
		return 1
	fi
	deploy.fileService.ensureUser || return 1
	deploy.fileService.ensureCertificates || return 1
	deploy.fileService.provisionReadACL || return 1
	deploy.fileService.installConfig || return 1
	deploy.fileService.installSudoers || return 1
	deploy.fileService.installLogTarget || return 1
	deploy.fileService.installEnvironment || return 1
	deploy.fileService.installUnitFile || return 1
	deploy.containerizedGoService.installImage "$source_binary" \
		"$LITE_NAS_FILE_SERVICE_IMAGE" "$LITE_NAS_REPO_ROOT/docker/file-service/Dockerfile" \
		file-service "$image_archive" "$writer_binary" || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] &&
		deploy.hasUsableSystemd &&
		systemctl cat lite-nas-file-service.service >/dev/null 2>&1; then
		systemctl stop lite-nas-file-service.service || return 1
	fi
	deploy.containerizedGoService.removeLegacyProfile \
		/etc/apparmor.d/usr.libexec.lite-nas.file-service /usr/libexec/lite-nas/file-service || return 1
	deploy.containerizedGoService.removeLegacyProfile \
		/etc/apparmor.d/usr.libexec.lite-nas.lite-nas-file-writer "$LITE_NAS_FILE_WRITER_BINARY_TARGET" || return 1
	deploy.containerizedGoService.installProfile "$LITE_NAS_FILE_SERVICE_PROFILE" || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_FILE_SERVICE_BINARY_TARGET" || return 1
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_FILE_WRITER_BINARY_TARGET" || return 1
	deploy.containerizedGoService.removeHostFile /etc/sudoers.d/lite-nas-file-writer || return 1
	deploy.fileService.removeLegacyWriterLink || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn \
		"$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/file-service.json" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
		deploy.enableAndRefreshService lite-nas-file-service.service
		return 0
	fi
	log.info "Skipping file-service enable/start."
}
