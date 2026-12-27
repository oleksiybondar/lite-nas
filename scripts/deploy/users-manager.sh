#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

# deploy.usersManager.deploy installs the privileged account container and host unit.
deploy.usersManager.deploy() {
	local binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-}"
	local user=lite-nas-users-manager
	local image
	image="lite-nas/users-manager:$(packageVersion.serviceImageTag)" || return 1
	local profile_source="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/usr.libexec.lite-nas.users-manager-container"
	local profile_target=/etc/apparmor.d/usr.libexec.lite-nas.users-manager-container
	local log_path=/var/log/lite-nas/users-manager.log
	local build_dir cache_dir
	for tool in getent groupadd id useradd install mktemp systemctl apparmor_parser chown chmod grep setfacl; do
		log.requireCommand "$tool" "Install Docker and systemd tooling before deploying Users Manager."
	done
	[ -f "$binary" ] || {
		log.error "Users Manager binary is missing."
		return 1
	}
	for host_path in /etc/pam.d/litenas-auth /etc/login.defs /etc/passwd /etc/group /etc/shadow /etc/gshadow; do
		if [ ! -f "$host_path" ] || [ -L "$host_path" ]; then
			log.error "Required regular host account or PAM file is missing: $host_path"
			return 1
		fi
	done
	for host_path in /home /var/cache/cracklib /var/lib/faillock; do
		if [ ! -d "$host_path" ] || [ -L "$host_path" ]; then
			log.error "Required host directory is missing: $host_path"
			return 1
		fi
	done
	if ! getent group "$user" >/dev/null; then groupadd --system "$user"; fi
	if ! id "$user" >/dev/null 2>&1; then useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid "$user" "$user"; fi
	# The administrator role group is an existing authorization contract.
	if ! getent group admin >/dev/null; then groupadd --system admin; fi
	for role_group in lite-nas-operator lite-nas-security; do
		if ! getent group "$role_group" >/dev/null; then groupadd --system "$role_group"; fi
	done
	if ! getent group sudo >/dev/null; then
		log.error "Users Manager requires the host sudo group."
		return 1
	fi
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing --user "$user" || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-auth-token-certificates.sh" --if-missing || return 1
	deploy.installMergedConfig "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/users-manager.conf" /etc/lite-nas/users-manager.conf "$user" lite-nas || return 1
	deploy.containerizedGoService.setConfigValue /etc/lite-nas/users-manager.conf messaging url \
		tls://lite-nas-nats-security:4222 tls://127.0.0.1:4222 || return 1
	if ! grep -Fxq 'output=file' /etc/lite-nas/users-manager.conf ||
		! grep -Fxq 'file_path=/var/log/lite-nas/users-manager.log' /etc/lite-nas/users-manager.conf; then
		log.error "Users Manager logging must use its single host log file."
		return 1
	fi
	install -d -m 0751 -o root -g lite-nas /var/log/lite-nas || return 1
	if [ -L "$log_path" ] || { [ -e "$log_path" ] && [ ! -f "$log_path" ]; }; then
		log.error "Expected a regular host log file: $log_path"
		return 1
	fi
	if [ ! -e "$log_path" ]; then install -m 0640 -o root -g "$user" /dev/null "$log_path" || return 1; fi
	chown "root:$user" "$log_path" || return 1
	chmod 0640 "$log_path" || return 1
	if getent passwd syslog >/dev/null; then
		setfacl -m u:syslog:r "$log_path" || return 1
	fi
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		log.requireCommand docker "Install Docker before deploying Users Manager."
		if [ -n "$image_archive" ]; then
			[ -f "$image_archive" ] || {
				log.error "Missing Users Manager image archive: $image_archive"
				return 1
			}
			docker load "--input=$image_archive" || return 1
		else
			build_dir="$(mktemp -d)" || return 1
			if ! install -m 0755 -- "$binary" "$build_dir/users-manager" ||
				! docker build --tag lite-nas/lite-nas-base:1.0.0 --file "$LITE_NAS_REPO_ROOT/docker/lite-nas-base/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/lite-nas-base" ||
				! docker build --tag "$image" --file "$LITE_NAS_REPO_ROOT/docker/users-manager/Dockerfile" "$build_dir"; then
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
	deploy.containerizedGoService.installResourceSlice users-manager /etc/systemd/system || return 1
	deploy.installGeneratedFile /etc/systemd/system/lite-nas-users-manager.service 0644 \
		packageVersion.renderImageUnit "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-users-manager.service" || return 1
	if [ "$should_start" = 1 ]; then deploy.enableAndRefreshService lite-nas-users-manager.service; fi
}
