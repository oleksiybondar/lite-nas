#!/usr/bin/env bash

if [ -n "${LITE_NAS_DEPLOY_CONTAINERIZED_GO_SERVICE_LOADED:-}" ]; then
	return 0
fi
readonly LITE_NAS_DEPLOY_CONTAINERIZED_GO_SERVICE_LOADED=1

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"

deploy.containerizedGoService.requireTools() {
	local tool
	for tool in apparmor_parser chmod chown cp cut dirname docker getent grep id install mktemp rm sed setfacl tr; do
		log.requireCommand "$tool" "Install Docker, AppArmor, and ACL tooling." || return 1
	done
}

deploy.containerizedGoService.installImage() {
	local binary="$1" image="$2" dockerfile="$3" binary_name="$4" archive="${5:-}" build_dir
	local image_user image_origin
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" = 1 ]; then
		[ -z "$archive" ] || [ -f "$archive" ] || {
			log.error "Missing container image archive: $archive"
			return 1
		}
		return 0
	fi
	if [ -n "$archive" ]; then
		[ -f "$archive" ] || {
			log.error "Missing container image archive: $archive"
			return 1
		}
		docker load "--input=$archive" || return 1
	else
		[ -f "$binary" ] || {
			log.error "Missing service binary: $binary"
			return 1
		}
		build_dir="$(mktemp -d)" || return 1
		if ! cp -a -- "$(dirname "$dockerfile")/." "$build_dir/" ||
			! docker build --tag lite-nas/lite-nas-base:1.0.0 \
				--file "$LITE_NAS_REPO_ROOT/docker/lite-nas-base/Dockerfile" \
				"$LITE_NAS_REPO_ROOT/docker/lite-nas-base" ||
			! install -m 0755 -- "$binary" "$build_dir/$binary_name" ||
			! docker build --tag "$image" --file "$dockerfile" "$build_dir"; then
			rm -rf -- "$build_dir"
			return 1
		fi
		rm -rf -- "$build_dir"
	fi
	image_user="$(docker image inspect --format='{{.Config.User}}' "$image")" || return 1
	image_origin="$(docker image inspect --format='{{index .Config.Labels "org.lite-nas.origin"}}' "$image")" || return 1
	if [ "$image_user" != '10001:10001' ] || [ "$image_origin" != lite-nas ]; then
		log.error "Unexpected identity or origin in container image: $image"
		return 1
	fi
	deploy.refreshDockerAideRules || return 1
}

deploy.containerizedGoService.installProfile() {
	local profile="$1"
	local source="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/$profile"
	local target="/etc/apparmor.d/$profile"
	if [ ! -f "$source" ]; then
		log.error "Missing container AppArmor profile: $source"
		return 1
	fi
	install -D -m 0644 "$source" "$target" || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		apparmor_parser -r -I /etc/apparmor.d "$target" || return 1
	fi
}

deploy.containerizedGoService.removeHostBinary() {
	local binary="$1"
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" = 1 ]; then
		return 0
	fi
	if [ -L "$binary" ]; then
		log.error "Refusing to remove a non-regular legacy service binary: $binary"
		return 1
	fi
	if [ ! -e "$binary" ]; then
		return 0
	fi
	if [ ! -f "$binary" ]; then
		log.error "Refusing to remove a non-regular legacy service binary: $binary"
		return 1
	fi
	rm -f -- "$binary"
}

deploy.containerizedGoService.prepareLogTarget() {
	local user="$1" group="$2" directory="$3" file="$4" legacy_file="${5:-}"
	local uid gid
	uid="$(id -u "$user")" || return 1
	gid="$(getent group "$group" | cut -d: -f3)" || return 1
	if [[ ! "$gid" =~ ^[0-9]+$ ]]; then
		log.error "Invalid group ID for $group"
		return 1
	fi
	if [ "$(dirname "$file")" != "$directory" ] || [[ "$file" != *.log ]]; then
		log.error "Expected a direct .log file under $directory: $file"
		return 1
	fi
	if [ -L "$directory" ] || { [ -e "$directory" ] && [ ! -d "$directory" ]; }; then
		log.error "Expected a LiteNAS log directory: $directory"
		return 1
	fi
	install -d -m 0751 -o root -g lite-nas "$directory" || return 1
	if [ -L "$file" ] || { [ -e "$file" ] && [ ! -f "$file" ]; }; then
		log.error "Expected a regular LiteNAS log file: $file"
		return 1
	fi
	if [ ! -e "$file" ]; then
		if [ -n "$legacy_file" ] && [ "$legacy_file" != "$file" ] && [ -f "$legacy_file" ]; then
			install -m 0640 -o "$uid" -g "$gid" "$legacy_file" "$file" || return 1
		else
			install -m 0640 -o "$uid" -g "$gid" /dev/null "$file" || return 1
		fi
	fi
	chown "$uid:$gid" "$file" && chmod 0640 "$file" || return 1
	if getent passwd syslog >/dev/null; then
		setfacl -m u:syslog:x "$directory" && setfacl -m u:syslog:r "$file" || return 1
	fi
}

deploy.containerizedGoService.installEnvironment() {
	local user="$1" group="$2" env_file="$3" prefix="$4" image="$5"
	shift 5
	local uid gid access_group group_id variable output
	uid="$(id -u "$user")" || return 1
	gid="$(getent group "$group" | cut -d: -f3)" || return 1
	if [ "$uid" -eq 0 ]; then
		log.error "Containerized services must use a non-root host UID: $user"
		return 1
	fi
	if [[ ! "$gid" =~ ^[0-9]+$ ]] || [[ ! "$image" =~ ^[A-Za-z0-9._:/-]+$ ]]; then
		log.error "Invalid container identity or image reference for $user"
		return 1
	fi
	output="${prefix}_UID=$uid\n${prefix}_GID=$gid\n${prefix}_IMAGE=$image\n"
	for access_group in "$@"; do
		group_id="$(getent group "$access_group" | cut -d: -f3)" || return 1
		if [[ ! "$group_id" =~ ^[0-9]+$ ]]; then
			log.error "Invalid group ID for $access_group"
			return 1
		fi
		variable="$(printf '%s' "$access_group" | tr '[:lower:]-' '[:upper:]_')"
		output+="${prefix}_${variable}_GID=$group_id\n"
	done
	printf '%b' "$output" | install -D -m 0600 /dev/stdin "$env_file"
}

deploy.containerizedGoService.setConfigValue() {
	local config_file="$1" section="$2" key="$3" value="$4" legacy_value="$5"
	local previous_container_value="/var/logs/${value##*/}"
	if [ "$(grep -Ec "^${key}=" "$config_file")" -gt 1 ]; then
		log.error "Duplicate $key in $config_file"
		return 1
	fi
	if [ "$key" = file_path ] && ! grep -Fxq 'output=file' "$config_file"; then
		log.error "Containerized file logging requires output=file: $config_file"
		return 1
	fi
	if grep -Fxq "$key=$value" "$config_file"; then
		return 0
	fi
	if grep -Fxq "$key=$legacy_value" "$config_file"; then
		sed -i "s|^${key}=.*$|${key}=${value}|" "$config_file" || return 1
		return 0
	fi
	if [ "$key" = file_path ] && grep -Fxq "$key=$previous_container_value" "$config_file"; then
		sed -i "s|^${key}=.*$|${key}=${value}|" "$config_file" || return 1
		return 0
	fi
	if [ "$key" = host_prefix ] && ! grep -Eq '^host_prefix=' "$config_file" &&
		grep -Fxq "[$section]" "$config_file"; then
		sed -i "/^\[${section}\]$/a${key}=${value}" "$config_file" || return 1
		return 0
	fi
	if [ "$key" = file_path ]; then
		log.error "Unsupported $key in $config_file; expected $legacy_value, $previous_container_value, or $value"
		return 1
	fi
	log.error "Unsupported $key in $config_file; expected $legacy_value or $value"
	return 1
}
