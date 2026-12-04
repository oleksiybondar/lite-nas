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
	local tools=(apparmor_parser awk cp find grep install mktemp rm systemctl)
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

deploy.apparmor.profileIdentity() {
	awk '
		/^[[:space:]]*profile[[:space:]]+/ {
			sub(/^[[:space:]]*profile[[:space:]]+/, "")
			sub(/[[:space:]].*$/, "")
			print
			exit
		}
	' "$1"
}

deploy.apparmor.unloadProfileFile() {
	local profile_path="$1"
	local profile_identity
	local profiles_file=/sys/kernel/security/apparmor/profiles

	profile_identity="$(deploy.apparmor.profileIdentity "$profile_path")"
	if [ -z "$profile_identity" ]; then
		log.error "Could not identify the AppArmor profile in $profile_path."
		return 1
	fi
	if [ ! -r "$profiles_file" ]; then
		log.error "Cannot verify whether AppArmor profile $profile_identity is loaded."
		return 1
	fi
	if ! grep -Fq -- "$profile_identity (" "$profiles_file"; then
		log.info "AppArmor profile $profile_identity was not loaded."
		return 0
	fi
	if ! apparmor_parser -R \
		-I "$LITE_NAS_APPARMOR_TARGET_DIR" \
		-I /etc/apparmor.d \
		"$profile_path"; then
		log.error "Could not unload AppArmor profile $profile_identity."
		return 1
	fi
	if grep -Fq -- "$profile_identity (" "$profiles_file"; then
		log.error "AppArmor profile $profile_identity remains loaded after removal."
		return 1
	fi
}

deploy.apparmor.removeRenamedLiteNASProfiles() {
	local source_profile
	local target_profile
	local package_profile
	local profile_file
	local source_identity
	local candidate
	local candidate_identity
	local seen_identity
	local seen_identity_name
	local -a candidates=()
	local -a removed_identities=()

	# A renamed profile keeps its filename, so unload old identities before copying the new policy.
	while IFS= read -r -d '' source_profile; do
		profile_file="${source_profile##*/}"
		source_identity="$(deploy.apparmor.profileIdentity "$source_profile")"
		[ -n "$source_identity" ] || continue
		target_profile="$LITE_NAS_APPARMOR_TARGET_DIR/$profile_file"
		package_profile="/usr/libexec/lite-nas/configs/etc/apparmor.d/$profile_file"
		candidates=()
		removed_identities=()
		[ ! -f "$target_profile" ] || candidates+=("$target_profile")
		[ ! -f "$package_profile" ] || candidates+=("$package_profile")

		for candidate in "${candidates[@]}"; do
			candidate_identity="$(deploy.apparmor.profileIdentity "$candidate")"
			if [ -z "$candidate_identity" ] || [ "$candidate_identity" = "$source_identity" ]; then
				continue
			fi
			seen_identity=0
			for seen_identity_name in "${removed_identities[@]}"; do
				if [ "$seen_identity_name" = "$candidate_identity" ]; then
					seen_identity=1
					break
				fi
			done
			if [ "$seen_identity" -eq 1 ]; then
				continue
			fi
			deploy.apparmor.unloadProfileFile "$candidate" || return 1
			removed_identities+=("$candidate_identity")
		done
	done < <(find "$LITE_NAS_APPARMOR_SOURCE_DIR" -maxdepth 1 -type f \
		-name 'usr.libexec.lite-nas.*' ! -name '*.bak' -print0)
}

deploy.apparmor.removeStaleLiteNASProfiles() {
	local profile_path
	local profile_name

	while IFS= read -r -d '' profile_path; do
		profile_name="${profile_path##*/}"
		if [ ! -f "$LITE_NAS_APPARMOR_SOURCE_DIR/$profile_name" ]; then
			deploy.apparmor.unloadProfileFile "$profile_path" || return 1
			rm -f -- "$profile_path" || return 1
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

	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		deploy.apparmor.removeRenamedLiteNASProfiles || return 1
	fi
	deploy.apparmor.installConfig
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		deploy.apparmor.removeStaleLiteNASProfiles || return 1
	fi
	deploy.apparmor.validateConfig

	if [ "$should_reload" = "1" ]; then
		deploy.apparmor.reloadConfig
		return 0
	fi

	log.info "Skipping AppArmor reload."
}
