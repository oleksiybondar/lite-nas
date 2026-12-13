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
	for tool in apparmor_parser basename chmod chown cp cut dirname docker getent grep id install mktemp rm sed setfacl tr; do
		log.requireCommand "$tool" "Install Docker, AppArmor, and ACL tooling." || return 1
	done
}

# Build or load the final image from a binary or packaged archive, then verify its identity.
deploy.containerizedGoService.installImage() {
	local binary="$1" image="$2" dockerfile="$3" binary_name="$4" archive="${5:-}" secondary_binary="${6:-}" secondary_binary_name="${7:-lite-nas-file-writer}" build_dir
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
			! install -m 0755 -- "$binary" "$build_dir/$binary_name"; then
			rm -rf -- "$build_dir"
			return 1
		fi
		if [ -n "$secondary_binary" ] &&
			! install -m 0755 -- "$secondary_binary" "$build_dir/$secondary_binary_name"; then
			rm -rf -- "$build_dir"
			return 1
		fi
		if ! docker build --tag "$image" --file "$dockerfile" "$build_dir"; then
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

# Install the resource-control slice alongside a container service unit.
deploy.containerizedGoService.installResourceSlice() {
	local service="$1" unit_dir="$2"
	local slice="system-lite_nas_${service//-/_}.slice"
	case "$service" in
	session-manager | auth | web-gateway | moments)
		local parent="system-lite_nas_user_facing"
		install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/$parent.slice" "$unit_dir/$parent.slice" || return 1
		slice="$parent-${service//-/_}.slice"
		;;
	esac
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/$slice" "$unit_dir/$slice"
}

# Install and load the named container AppArmor profile from repository policy.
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

# Remove a regular legacy host executable; validation mode leaves host state untouched.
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

# Remove a regular legacy host policy file without following symlinks.
deploy.containerizedGoService.removeHostFile() {
	local path="$1"
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" = 1 ]; then
		return 0
	fi
	if [ -L "$path" ] || { [ -e "$path" ] && [ ! -f "$path" ]; }; then
		log.error "Refusing to remove a non-regular legacy file: $path"
		return 1
	fi
	rm -f -- "$path"
}

# Unload and remove the old host-executable profile before replacing its service.
deploy.containerizedGoService.removeLegacyProfile() {
	local profile_file="$1" profile_name="$2"
	local loaded_profiles=/sys/kernel/security/apparmor/profiles
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" = 1 ]; then
		return 0
	fi
	if [ ! -e "$profile_file" ] && [ ! -L "$profile_file" ]; then
		return 0
	fi
	if [ -L "$profile_file" ] || [ ! -f "$profile_file" ]; then
		log.error "Refusing to remove a non-regular legacy AppArmor profile: $profile_file"
		return 1
	fi
	if [ -r "$loaded_profiles" ] && grep -Fq "$profile_name " "$loaded_profiles"; then
		apparmor_parser -R "$profile_file" || return 1
	fi
	rm -f -- "$profile_file"
}

# Grants the host admin and sudo groups directory listing and file reads on
# active LiteNAS application logs. Callers pass only validated regular files.
deploy.containerizedGoService.grantAdminLogReads() {
	local directory="$1"
	shift
	[ "$directory" = /var/log/lite-nas ] || return 0
	local group
	for group in admin sudo; do
		if ! getent group "$group" >/dev/null; then
			continue
		fi
		setfacl -m "g:$group:rx" -- "$directory" || return 1
		if [ "$#" -gt 0 ]; then
			setfacl -m "g:$group:r" -- "$@" || return 1
		fi
	done
}

# Create the single host log file with runtime ownership and rsyslog read access.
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
	deploy.containerizedGoService.grantAdminLogReads "$directory" "$file"
}

# Generate the host UID/GID and required supplementary GIDs consumed by systemd.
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
	deploy.installGeneratedFile "$env_file" 0600 \
		printf '%b' "$output"
}

# Install one service's packaged rules and the shared rsyslog/AppArmor inputs.
deploy.containerizedGoService.installLogAnalysisDropIn() {
	local source="$1"
	local target
	local rules_user=lite-nas-log-analysis
	local rsyslog_source="$LITE_NAS_REPO_ROOT/configs/etc/rsyslog.d/30-lite-nas-log-analysis.conf"
	local rsyslog_target=/etc/rsyslog.d/30-lite-nas-log-analysis.conf
	local apparmor_source="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/rsyslog.d/lite-nas-log-analysis"
	local apparmor_target=/etc/apparmor.d/rsyslog.d/lite-nas-log-analysis
	target="/etc/lite-nas/log-analysis/rules.d/$(basename "$source")"

	if [ ! -f "$source" ] || [ ! -f "$rsyslog_source" ] || [ ! -f "$apparmor_source" ]; then
		log.error "Missing Log Analysis forwarding or rule input."
		return 1
	fi
	install -D -m 0644 "$rsyslog_source" "$rsyslog_target" || return 1
	install -D -m 0644 "$apparmor_source" "$apparmor_target" || return 1
	if ! getent passwd "$rules_user" >/dev/null; then
		return 0
	fi
	install -d -m 0750 -o "$rules_user" -g lite-nas "$(dirname "$target")" || return 1
	if [ -L "$target" ] || { [ -e "$target" ] && [ ! -f "$target" ]; }; then
		log.error "Expected a regular Log Analysis rule drop-in: $target"
		return 1
	fi
	if [ ! -e "$target" ]; then
		install -m 0640 -o "$rules_user" -g lite-nas "$source" "$target" || return 1
	else
		chown "$rules_user:lite-nas" "$target" || return 1
		chmod 0640 "$target" || return 1
	fi
}

# Apply changed forwarding inputs once, even when multiple services deploy together.
deploy.containerizedGoService.activateLogAnalysisForwarding() (
	local profiles=/sys/kernel/security/apparmor/profiles
	local rsyslog_profile=/etc/apparmor.d/usr.sbin.rsyslogd
	local runtime=/run/lite-nas-log-analysis-deploy
	local rules_file fingerprint
	local inputs=(
		/etc/rsyslog.d/30-lite-nas-log-analysis.conf
		/etc/apparmor.d/rsyslog.d/lite-nas-log-analysis
	)

	if ! deploy.hasUsableSystemd; then
		log.warn "Systemd is unavailable; skipping Log Analysis forwarding activation."
		return 0
	fi
	log.requireCommand rsyslogd "Install rsyslog and retry." || return 1
	log.requireCommand flock "Install util-linux and retry." || return 1
	install -d -m 0700 "$runtime" || return 1
	exec 9>"$runtime/activation.lock" || return 1
	flock -x 9 || return 1

	for rules_file in /etc/lite-nas/log-analysis/rules.d/*.json; do
		[ -f "$rules_file" ] && inputs+=("$rules_file")
	done
	fingerprint="$(sha256sum -- "${inputs[@]}")" || return 1
	if [ -f "$runtime/applied" ] && [ "$(cat "$runtime/applied")" = "$fingerprint" ]; then
		return 0
	fi

	# A broken rsyslog configuration must be caught while both services still run.
	rsyslogd -N1 >/dev/null || return 1
	if [ -r "$profiles" ] && [ -f "$rsyslog_profile" ] && grep -q '^rsyslogd ' "$profiles"; then
		apparmor_parser -r -T -W "$rsyslog_profile" || return 1
	fi
	if systemctl cat lite-nas-log-analysis.service >/dev/null 2>&1; then
		systemctl try-restart lite-nas-log-analysis.service || return 1
	fi
	systemctl restart rsyslog.service || return 1
	printf '%s\n' "$fingerprint" >"$runtime/applied"
)

# Migrate only known legacy config values to the container's fixed mount paths.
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
