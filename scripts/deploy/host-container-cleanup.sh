#!/usr/bin/env bash

if [ -n "${LITE_NAS_DEPLOY_HOST_CONTAINER_CLEANUP_LOADED:-}" ]; then
	return 0
fi
readonly LITE_NAS_DEPLOY_HOST_CONTAINER_CLEANUP_LOADED=1

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"

deploy.hostContainerCleanup.isUbuntuCore() {
	if [ -r /etc/os-release ] && (
		# shellcheck disable=SC1091
		. /etc/os-release
		[ "${ID:-}" = ubuntu-core ] || [ "${VARIANT_ID:-}" = core ] ||
			[ "${VARIANT:-}" = "Ubuntu Core" ]
	); then
		return 0
	fi

	dpkg-query -W -f='${db:Status-Abbrev}' ubuntu-core 2>/dev/null | grep -q '^ii'
}

deploy.hostContainerCleanup.removeLegacyPackages() {
	local package
	local package_status
	local removal_plan
	local service
	local installed_packages=()
	local container_packages=(
		nginx nginx-common nginx-core nginx-full nginx-light nginx-extras
		nats-server postfix
	)

	if deploy.hostContainerCleanup.isUbuntuCore; then
		log.info "Skipping legacy host-package cleanup on Ubuntu Core."
		return 0
	fi

	for package in "${container_packages[@]}"; do
		package_status="$(dpkg-query -W -f='${db:Status-Abbrev}' "$package" 2>/dev/null || true)"
		if [[ "$package_status" == ii* ]]; then
			installed_packages+=("$package")
		fi
	done
	if [ "${#installed_packages[@]}" -eq 0 ]; then
		return 0
	fi

	removal_plan="$(apt-get -s remove "${installed_packages[@]}")" || return 1
	if grep -Eq '^Remv[[:space:]]+ubuntu-core([^[:space:]]*)?([[:space:]]|$)' <<<"$removal_plan"; then
		log.info "Skipping legacy host-package cleanup because apt would remove Ubuntu Core."
		return 0
	fi
	if grep -Eq '^Remv[[:space:]]+lite-nas([[:space:]:]|$)' <<<"$removal_plan"; then
		log.error "Removing legacy host packages would also remove LiteNAS; refusing cleanup."
		return 1
	fi

	for service in nginx.service nats-server.service postfix.service; do
		systemctl stop "$service" 2>/dev/null || true
	done
	apt-get remove -y "${installed_packages[@]}"
}

deploy.hostContainerCleanup.removeLegacyAppArmorProfiles() {
	local profile
	local profile_path
	local legacy_profiles=(usr.sbin.nginx usr.lib.postfix.sbin)

	if deploy.hostContainerCleanup.isUbuntuCore; then
		return 0
	fi

	for profile in "${legacy_profiles[@]}"; do
		profile_path="/etc/apparmor.d/$profile"
		if [ -e "$profile_path" ] || [ -L "$profile_path" ]; then
			if ! apparmor_parser -R -I /etc/apparmor.d "$profile_path"; then
				log.info "Legacy AppArmor profile $profile was not loaded; removing its file."
			fi
			rm -f -- "$profile_path"
		fi
	done
}

deploy.hostContainerCleanup.run() {
	deploy.hostContainerCleanup.removeLegacyPackages || return 1
	deploy.hostContainerCleanup.removeLegacyAppArmorProfiles
}
