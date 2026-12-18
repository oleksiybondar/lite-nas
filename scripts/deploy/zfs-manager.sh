#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

# Builds and installs the ZFS RPC container and its host service unit.
deploy.zfsManager.deploy() {
	local binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-}"
	local user=lite-nas-zfs-manager
	local image
	image="lite-nas/zfs-manager:$(packageVersion.serviceImageTag)" || return 1
	local build_dir cache_dir profile_source profile_target
	profile_source="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/usr.libexec.lite-nas.zfs-manager-container"
	profile_target=/etc/apparmor.d/usr.libexec.lite-nas.zfs-manager-container
	for tool in getent groupadd id useradd install mktemp systemctl apparmor_parser setfacl; do
		log.requireCommand "$tool" "Install Docker and systemd tooling before deploying ZFS Manager."
	done
	if [ ! -f "$binary" ]; then
		log.error "ZFS Manager binary is missing."
		return 1
	fi
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] && [ ! -c /dev/zfs ]; then
		log.requireCommand modprobe "Install kmod to load the host ZFS module."
		modprobe zfs || return 1
	fi
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] && { [ ! -c /dev/zfs ] || [ ! -x /usr/sbin/zfs ] || [ ! -x /usr/sbin/zpool ]; }; then
		log.error "ZFS Manager requires its binary, host /dev/zfs, zfs, and zpool."
		return 1
	fi
	if ! getent group "$user" >/dev/null; then groupadd --system "$user"; fi
	if ! id "$user" >/dev/null 2>&1; then useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid "$user" "$user"; fi
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing --user "$user" || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-auth-token-certificates.sh" --if-missing || return 1
	deploy.installMergedConfig "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/zfs-manager.conf" /etc/lite-nas/zfs-manager.conf "$user" lite-nas || return 1
	deploy.containerizedGoService.setConfigValue /etc/lite-nas/zfs-manager.conf messaging url \
		tls://lite-nas-nats-operational:4222 tls://127.0.0.1:4222 || return 1
	# Merged upgrades retain the former stdout default unless migrated.
	sed -i 's/^output=stdout$/output=file/' /etc/lite-nas/zfs-manager.conf || return 1
	if ! grep -Fxq 'output=file' /etc/lite-nas/zfs-manager.conf ||
		! grep -Fxq 'file_path=/var/log/lite-nas/zfs-manager.log' /etc/lite-nas/zfs-manager.conf; then
		log.error "ZFS Manager logging must use its host file mount."
		return 1
	fi
	install -d -m 0751 -o root -g lite-nas /var/log/lite-nas || return 1
	local log_path=/var/log/lite-nas/zfs-manager.log
	if [ -L "$log_path" ] || { [ -e "$log_path" ] && [ ! -f "$log_path" ]; }; then
		log.error "Expected a regular host log file: $log_path"
		return 1
	fi
	if [ ! -e "$log_path" ]; then
		# The current container invokes host ZFS tools as root.
		install -m 0640 -o root -g "$user" /dev/null "$log_path" || return 1
	fi
	chown "root:$user" "$log_path" || return 1
	chmod 0640 "$log_path" || return 1
	if getent passwd syslog >/dev/null; then
		setfacl -m u:syslog:r "$log_path" || return 1
	fi
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		log.requireCommand docker "Install Docker before deploying ZFS Manager."
		if [ -n "$image_archive" ]; then
			[ -f "$image_archive" ] || {
				log.error "Missing ZFS Manager image archive: $image_archive"
				return 1
			}
			docker load "--input=$image_archive" || return 1
		else
			build_dir="$(mktemp -d)" || return 1
			# Local builds need the shared base before building this child image.
			if ! install -m 0755 -- "$binary" "$build_dir/zfs-manager" ||
				! docker build --tag lite-nas/lite-nas-base:1.0.0 --file "$LITE_NAS_REPO_ROOT/docker/lite-nas-base/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/lite-nas-base" ||
				! docker build --tag lite-nas/lite-nas-zfs:1.0.0 --file "$LITE_NAS_REPO_ROOT/docker/lite-nas-zfs/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/lite-nas-zfs" ||
				! docker build --tag "$image" --file "$LITE_NAS_REPO_ROOT/docker/zfs-manager/Dockerfile" "$build_dir"; then
				rm -rf "$build_dir"
				return 1
			fi
			rm -rf "$build_dir"
		fi
		deploy.refreshDockerAideRules || return 1
	fi
	cache_dir="$(mktemp -d)" || return 1
	install -D -m 0644 -- "$profile_source" "$profile_target" || return 1
	if ! apparmor_parser -Q -W -L "$cache_dir" -I /etc/apparmor.d "$profile_target"; then
		rm -rf "$cache_dir"
		return 1
	fi
	rm -rf "$cache_dir"
	if [ "$should_start" = 1 ]; then apparmor_parser -r -I /etc/apparmor.d "$profile_target" || return 1; fi
	deploy.containerizedGoService.installResourceSlice zfs-manager /etc/systemd/system || return 1
	deploy.installGeneratedFile /etc/systemd/system/lite-nas-zfs-manager.service 0644 \
		packageVersion.renderImageUnit "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-zfs-manager.service" || return 1
	if [ "$should_start" = 1 ]; then deploy.enableAndRefreshService lite-nas-zfs-manager.service; fi
}
