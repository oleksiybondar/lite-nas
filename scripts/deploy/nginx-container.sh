#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"

# Install the LiteNAS Nginx image and its host integration.
deploy.nginxContainer.deploy() {
	if [ "${LITE_NAS_NGINX_CONTAINER_DEPLOYED:-0}" = 1 ]; then return 0; fi
	local should_start="${1:-1}"
	local image_archive="${2:-${LITE_NAS_NGINX_IMAGE_ARCHIVE:-}}"
	local image=lite-nas/nginx:local
	local user=lite-nas-nginx
	local uid gid file profile_source profile_target cache_dir
	profile_source="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/usr.libexec.lite-nas.nginx-container"
	profile_target=/etc/apparmor.d/usr.libexec.lite-nas.nginx-container
	for tool in docker getent groupadd id useradd install setfacl apparmor_parser; do
		log.requireCommand "$tool" "Install Docker, ACL, and AppArmor tooling before deploying Nginx."
	done
	if ! getent group lite-nas >/dev/null; then groupadd --system lite-nas; fi
	if ! getent group "$user" >/dev/null; then groupadd --system "$user"; fi
	if ! id "$user" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid "$user" "$user"
	fi
	uid="$(id -u "$user")" || return 1
	gid="$(id -g "$user")" || return 1
	if [[ ! "$uid" =~ ^[0-9]+$ ]] || [[ ! "$gid" =~ ^[0-9]+$ ]]; then
		log.error "Could not resolve Nginx runtime identity."
		return 1
	fi
	# The image account remains named lite-nas-nginx; host IDs preserve bind-mount ACLs.
	install -d -m 0751 -o root -g lite-nas /var/log/lite-nas || return 1
	for file in nginx-access.log nginx-error.log; do
		local path="/var/log/lite-nas/$file"
		if [ -L "$path" ] || { [ -e "$path" ] && [ ! -f "$path" ]; }; then
			log.error "Expected a regular Nginx log file: $path"
			return 1
		fi
		if [ ! -e "$path" ]; then
			install -m 0640 -o "$user" -g "$user" /dev/null "$path" || return 1
		fi
		chown "$user:$user" "$path" && chmod 0640 "$path" || return 1
		if getent passwd syslog >/dev/null; then setfacl -m u:syslog:r "$path" || return 1; fi
	done
	for file in server.crt server.key moments.crt moments.key; do
		if [ ! -f "/etc/lite-nas/certificates/nginx/$file" ]; then
			log.error "Missing Nginx certificate: $file"
			return 1
		fi
		setfacl -m "u:$user:r" "/etc/lite-nas/certificates/nginx/$file" || return 1
	done
	for directory in /etc/lite-nas /etc/lite-nas/certificates; do
		setfacl -m "u:$user:--x" "$directory" || return 1
	done
	setfacl -m "u:$user:rx" /etc/lite-nas/certificates/nginx || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		if [ -n "$image_archive" ]; then
			docker load "--input=$image_archive" || return 1
		else
			docker build --tag lite-nas/lite-nas-base:1.0.0 \
				--file "$LITE_NAS_REPO_ROOT/docker/lite-nas-base/Dockerfile" \
				"$LITE_NAS_REPO_ROOT/docker/lite-nas-base" || return 1
			docker build --tag "$image" \
				--file "$LITE_NAS_REPO_ROOT/docker/nginx/Dockerfile" \
				"$LITE_NAS_REPO_ROOT/docker/nginx" || return 1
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
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		apparmor_parser -r -I /etc/apparmor.d "$profile_target" || return 1
	fi
	printf 'NGINX_UID=%s\nNGINX_GID=%s\nNGINX_IMAGE=%s\n' "$uid" "$gid" "$image" |
		install -D -m 0600 /dev/stdin /etc/lite-nas/nginx.env || return 1
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-nginx.service" /etc/systemd/system/lite-nas-nginx.service || return 1
	# Existing backup specs are retained by config deployment, so add new entries on upgrades.
	if [ -f /etc/lite-nas/backup.d/nginx.conf ]; then
		if ! grep -Fq 'lite-nas-nginx.service' /etc/lite-nas/backup.d/nginx.conf; then
			if grep -Fxq 'restart_units=' /etc/lite-nas/backup.d/nginx.conf; then
				sed -i 's/^restart_units=$/restart_units=lite-nas-nginx.service/' /etc/lite-nas/backup.d/nginx.conf
			else
				sed -i '/^restart_units=/ s/$/,lite-nas-nginx.service/' /etc/lite-nas/backup.d/nginx.conf
			fi
		fi
		if ! grep -Fxq 'path=/etc/lite-nas/nginx.env' /etc/lite-nas/backup.d/nginx.conf; then
			printf '\n[file.nginx-identity]\npath=/etc/lite-nas/nginx.env\noptional=true\n' >>/etc/lite-nas/backup.d/nginx.conf
		fi
	fi
	if [ -f /etc/lite-nas/backup.d/apparmor.conf ] &&
		! grep -Fxq 'path=/etc/apparmor.d/usr.libexec.lite-nas.nginx-container' /etc/lite-nas/backup.d/apparmor.conf; then
		printf '\n[file.nginx-container]\npath=/etc/apparmor.d/usr.libexec.lite-nas.nginx-container\n' >>/etc/lite-nas/backup.d/apparmor.conf
	fi
	if [ -f /etc/lite-nas/backup.d/systemd.conf ] &&
		! grep -Fxq 'path=/etc/systemd/system/lite-nas-nginx.service' /etc/lite-nas/backup.d/systemd.conf; then
		printf '\n[file.nginx-container]\npath=/etc/systemd/system/lite-nas-nginx.service\noptional=true\n' >>/etc/lite-nas/backup.d/systemd.conf
	fi
	if [ "$should_start" = 1 ]; then
		# Stop the old listener before the container binds ports 80 and 443.
		systemctl disable --now nginx.service 2>/dev/null || true
		deploy.enableAndRefreshService lite-nas-nginx.service
	fi
	LITE_NAS_NGINX_CONTAINER_DEPLOYED=1
}
