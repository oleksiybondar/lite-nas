#!/usr/bin/env bash

if [ -n "${LITE_NAS_DEPLOY_APPARMOR_LOADED:-}" ]; then
	return 0
fi
readonly LITE_NAS_DEPLOY_APPARMOR_LOADED=1

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"

readonly LITE_NAS_APPARMOR_SOURCE_DIR="${LITE_NAS_APPARMOR_SOURCE_DIR:-$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d}"
readonly LITE_NAS_APPARMOR_TARGET_DIR="${LITE_NAS_APPARMOR_TARGET_DIR:-/etc/apparmor.d}"

deploy.apparmor.requireTools() {
	local tool
	local tools=(apparmor_parser cp find install mktemp rm systemctl)
	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required AppArmor tooling and retry."
	done
}

deploy.apparmor.installConfig() {
	if [ ! -d "$LITE_NAS_APPARMOR_SOURCE_DIR" ]; then
		log.error "Missing AppArmor config source directory: $LITE_NAS_APPARMOR_SOURCE_DIR"
		exit 1
	fi

	install -d -m 0755 "$LITE_NAS_APPARMOR_TARGET_DIR"
	cp -a "$LITE_NAS_APPARMOR_SOURCE_DIR/." "$LITE_NAS_APPARMOR_TARGET_DIR/"
}

deploy.apparmor.eachManagedProfile() {
	find "$LITE_NAS_APPARMOR_TARGET_DIR" -maxdepth 1 -type f \
		-name 'usr.libexec.lite-nas.*' \
		! -name '*.bak' \
		-print0
}

deploy.apparmor.removeStaleLiteNASProfiles() {
	local profile_path
	local profile_name

	while IFS= read -r -d '' profile_path; do
		profile_name="${profile_path##*/}"
		if [ ! -f "$LITE_NAS_APPARMOR_SOURCE_DIR/$profile_name" ]; then
			if ! apparmor_parser -R \
				-I "$LITE_NAS_APPARMOR_TARGET_DIR" \
				-I /etc/apparmor.d \
				"$profile_path"; then
				log.info "Stale LiteNAS AppArmor profile $profile_name was not loaded; removing its file."
			fi
			rm -f -- "$profile_path"
		fi
	done < <(deploy.apparmor.eachManagedProfile)
}

deploy.apparmor.validateConfig() {
	local profile_path
	local parser_cache_dir

	parser_cache_dir="$(mktemp -d)"

	while IFS= read -r -d '' profile_path; do
		apparmor_parser -Q -W -L "$parser_cache_dir" \
			-I "$LITE_NAS_APPARMOR_TARGET_DIR" \
			-I /etc/apparmor.d \
			"$profile_path"
	done < <(deploy.apparmor.eachManagedProfile)

	rm -rf "$parser_cache_dir"
}

deploy.apparmor.reloadConfig() {
	local profile_path

	while IFS= read -r -d '' profile_path; do
		apparmor_parser -r \
			-I "$LITE_NAS_APPARMOR_TARGET_DIR" \
			-I /etc/apparmor.d \
			"$profile_path"
	done < <(deploy.apparmor.eachManagedProfile)

	if command -v systemctl >/dev/null 2>&1 && systemctl list-unit-files apparmor.service >/dev/null 2>&1; then
		systemctl reload apparmor.service || systemctl restart apparmor.service || true
	fi
}

deploy.apparmor.deploy() {
	local should_reload="${1:-1}"

	deploy.apparmor.installConfig
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		deploy.apparmor.removeStaleLiteNASProfiles
	fi
	deploy.apparmor.validateConfig

	if [ "$should_reload" = "1" ]; then
		deploy.apparmor.reloadConfig
		return 0
	fi

	log.info "Skipping AppArmor reload."
}
