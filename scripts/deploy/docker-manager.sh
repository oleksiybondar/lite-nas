#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

# Installs the Docker manager image, socket permissions, AppArmor profile, and unit.
deploy.dockerManager.deploy() {
	local binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-}"
	local user=lite-nas-docker-manager
	local image
	image="lite-nas/docker-manager:$(packageVersion.serviceImageTag)" || return 1
	local uid gid docker_gid litenas_gid socket_gid profile_source profile_target build_dir cache_dir env_file
	profile_source="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/usr.libexec.lite-nas.docker-manager-container"
	profile_target=/etc/apparmor.d/usr.libexec.lite-nas.docker-manager-container
	env_file=/etc/lite-nas/docker-manager.env
	for tool in getent groupadd id useradd usermod install apparmor_parser mktemp stat systemctl setfacl; do
		log.requireCommand "$tool" "Install Docker, AppArmor, and systemd tooling before deploying Docker manager."
	done
	if { [ -z "$image_archive" ] && [ ! -f "$binary" ]; } ||
		{ [ -n "$image_archive" ] && [ ! -f "$image_archive" ]; } ||
		! getent group docker >/dev/null; then
		log.error "Docker Manager binary, image archive, or host docker group is missing."
		return 1
	fi
	docker_gid="$(getent group docker | cut -d: -f3)" || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		log.requireCommand docker "Install Docker before deploying Docker Manager."
		if [ ! -S /var/run/docker.sock ]; then
			log.error "Docker socket is not available at /var/run/docker.sock."
			return 1
		fi
		socket_gid="$(stat -c %g /var/run/docker.sock)" || return 1
		if [ "$socket_gid" != "$docker_gid" ]; then
			log.error "Docker socket GID $socket_gid does not match the host docker group GID $docker_gid."
			return 1
		fi
	fi
	if ! getent group lite-nas >/dev/null; then groupadd --system lite-nas; fi
	litenas_gid="$(getent group lite-nas | cut -d: -f3)" || return 1
	if ! getent group "$user" >/dev/null; then groupadd --system "$user"; fi
	if ! id "$user" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid "$user" --groups lite-nas "$user"
	else
		usermod --gid "$user" --append --groups lite-nas "$user"
	fi
	uid="$(id -u "$user")" || return 1
	gid="$(getent group "$user" | cut -d: -f3)" || return 1
	if [[ ! "$uid" =~ ^[0-9]+$ ]] || [[ ! "$gid" =~ ^[0-9]+$ ]] ||
		[[ ! "$docker_gid" =~ ^[0-9]+$ ]] || [[ ! "$litenas_gid" =~ ^[0-9]+$ ]]; then
		log.error "Could not resolve numeric Docker manager and docker group IDs."
		return 1
	fi
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing --user "$user" || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-auth-token-certificates.sh" --if-missing || return 1
	deploy.installMergedConfig "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/docker-manager.conf" /etc/lite-nas/docker-manager.conf "$user" lite-nas || return 1
	deploy.containerizedGoService.setConfigValue /etc/lite-nas/docker-manager.conf messaging url \
		tls://lite-nas-nats-operational:4222 tls://127.0.0.1:4222 || return 1
	# Merged upgrades retain the former stdout default unless migrated.
	sed -i 's/^output=stdout$/output=file/' /etc/lite-nas/docker-manager.conf || return 1
	if ! grep -Fxq 'output=file' /etc/lite-nas/docker-manager.conf ||
		! grep -Fxq 'file_path=/var/log/lite-nas/docker-manager.log' /etc/lite-nas/docker-manager.conf; then
		log.error "Docker manager logging must use its host file mount."
		return 1
	fi
	install -d -m 0751 -o root -g lite-nas /var/log/lite-nas || return 1
	local log_path=/var/log/lite-nas/docker-manager.log
	if [ -L "$log_path" ] || { [ -e "$log_path" ] && [ ! -f "$log_path" ]; }; then
		log.error "Expected a regular host log file: $log_path"
		return 1
	fi
	if [ ! -e "$log_path" ]; then
		install -m 0640 -o "$user" -g "$user" /dev/null "$log_path" || return 1
	fi
	chown "$user:$user" "$log_path" || return 1
	chmod 0640 "$log_path" || return 1
	if getent passwd syslog >/dev/null; then
		setfacl -m u:syslog:r "$log_path" || return 1
	fi
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		if [ -n "$image_archive" ]; then
			[ -f "$image_archive" ] || {
				log.error "Missing Docker Manager image archive: $image_archive"
				return 1
			}
			docker load "--input=$image_archive" || return 1
		else
			build_dir="$(mktemp -d)" || return 1
			if ! install -m 0755 "$binary" "$build_dir/docker-manager" ||
				! install -m 0644 "$LITE_NAS_REPO_ROOT/docker/docker-manager/passwd" "$build_dir/passwd" ||
				! install -m 0644 "$LITE_NAS_REPO_ROOT/docker/docker-manager/group" "$build_dir/group" ||
				! docker build --tag "$image" --file "$LITE_NAS_REPO_ROOT/docker/docker-manager/Dockerfile" "$build_dir"; then
				rm -rf "$build_dir"
				return 1
			fi
			rm -rf "$build_dir"
		fi
		deploy.refreshDockerAideRules || return 1
	fi
	cache_dir="$(mktemp -d)" || return 1
	install -D -m 0644 -o root -g root "$profile_source" "$profile_target" || return 1
	if ! apparmor_parser -Q -W -L "$cache_dir" -I /etc/apparmor.d "$profile_target"; then
		rm -rf "$cache_dir"
		return 1
	fi
	rm -rf "$cache_dir"
	if [ "$should_start" = 1 ]; then apparmor_parser -r -I /etc/apparmor.d "$profile_target" || return 1; fi
	deploy.installGeneratedFile "$env_file" 0600 \
		printf 'DOCKER_MANAGER_UID=%s\nDOCKER_MANAGER_GID=%s\nDOCKER_GROUP_ID=%s\nLITE_NAS_GROUP_ID=%s\nDOCKER_MANAGER_IMAGE=%s\n' "$uid" "$gid" "$docker_gid" "$litenas_gid" "$image" || return 1
	deploy.containerizedGoService.installResourceSlice docker-manager /etc/systemd/system || return 1
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-docker-manager.service" /etc/systemd/system/lite-nas-docker-manager.service || return 1
	if [ "$should_start" = 1 ]; then deploy.enableAndRefreshService lite-nas-docker-manager.service; fi
}
