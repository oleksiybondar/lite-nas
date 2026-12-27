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

deploy.hostContainerCleanup.validateRemovalPlan() {
	local package
	local removal
	local removal_plan
	local requested
	local -a packages=("$@")
	local -a removals=()
	local requested_package
	local requested_count
	local installation

	if [ "${#packages[@]}" -eq 0 ]; then
		return 0
	fi

	for package in "${packages[@]}"; do
		case "$package" in
		nginx | nginx-common | nginx-core | nginx-full | nginx-light | nginx-extras | nats-server | postfix) ;;
		lite-nas | bsd-mailx)
			if ! deploy.hostContainerCleanup.isLocalSourceDeploy; then
				log.error "Refusing to remove $package outside a local source deployment."
				return 1
			fi
			;;
		*)
			log.error "Refusing to remove an unsupported legacy package: $package"
			return 1
			;;
		esac
	done

	removal_plan="$(LC_ALL=C apt-get -s -o DPkg::Lock::Timeout=3600 --no-auto-remove remove "${packages[@]}")" || {
		log.error "Could not simulate removal of legacy host packages; leaving them installed."
		return 1
	}
	while IFS= read -r removal; do
		[ -n "$removal" ] && removals+=("$removal")
	done < <(sed -n 's/^\(Remv\|Purg\) \([^ ]*\).*/\2/p' <<<"$removal_plan")

	if deploy.hostContainerCleanup.isLocalSourceDeploy; then
		while IFS= read -r installation; do
			[ -z "$installation" ] && continue
			log.error "APT would install $installation during local source cleanup; refusing package removal."
			return 1
		done < <(sed -n 's/^Inst \([^ ]*\).*/\1/p' <<<"$removal_plan")
	fi

	for removal in "${removals[@]}"; do
		requested=0
		for requested_package in "${packages[@]}"; do
			if [ "$removal" = "$requested_package" ]; then
				requested=1
				break
			fi
		done
		if [ "$requested" -ne 1 ]; then
			if [ "$removal" = "lite-nas" ]; then
				local installed_version
				installed_version="$(dpkg-query -W -f='${Version}' lite-nas 2>/dev/null || printf 'unknown')"
				log.error "APT would also remove LiteNAS ($installed_version); upgrade the installed LiteNAS package to 0.42.0 or newer before removing legacy host services."
				return 1
			fi
			log.error "APT would also remove $removal; refusing legacy package cleanup."
			return 1
		fi
	done

	for requested_package in "${packages[@]}"; do
		requested_count=0
		for removal in "${removals[@]}"; do
			if [ "$removal" = "$requested_package" ]; then
				((requested_count += 1))
			fi
		done
		if [ "$requested_count" -ne 1 ]; then
			log.error "APT's legacy package removal plan did not include $requested_package exactly once; refusing cleanup."
			return 1
		fi
	done

	if [ "${#removals[@]}" -ne "${#packages[@]}" ]; then
		log.error "APT's legacy package removal plan did not match the requested packages; refusing cleanup."
		return 1
	fi
}

deploy.hostContainerCleanup.executeRemoval() {
	local package
	local postfix_requested=0
	local temporary_mask=0
	local unit_state
	local removal_status

	for package in "$@"; do
		if [ "$package" = "postfix" ]; then
			postfix_requested=1
			break
		fi
	done

	if [ "$postfix_requested" -eq 1 ] && deploy.hasUsableSystemd; then
		# Postfix's queue-directory trigger restarts the matching systemd unit during removal.
		unit_state="$(systemctl is-enabled postfix.service 2>/dev/null || true)"
		case "$unit_state" in
		masked | masked-runtime) ;;
		*)
			if systemctl is-active --quiet postfix.service; then
				systemctl stop postfix.service || return 1
			fi
			systemctl mask --runtime postfix.service || {
				log.error "Could not temporarily mask postfix.service during host-package removal."
				return 1
			}
			temporary_mask=1
			;;
		esac
	fi

	if LC_ALL=C apt-get -y -o DPkg::Lock::Timeout=3600 --no-auto-remove remove "$@"; then
		removal_status=0
	else
		removal_status=$?
	fi

	if [ "$temporary_mask" -eq 1 ] && ! systemctl unmask --runtime postfix.service; then
		log.error "Could not remove the temporary runtime mask from postfix.service."
		return 1
	fi
	return "$removal_status"
}

deploy.hostContainerCleanup.isLocalSourceDeploy() {
	[ "${LITE_NAS_LOCAL_SOURCE_DEPLOY:-0}" = "1" ]
}

deploy.hostContainerCleanup.isPackageInstalled() {
	dpkg-query -W -f='${db:Status-Abbrev}' "$1" 2>/dev/null | grep -q '^ii'
}

deploy.hostContainerCleanup.installedLegacyPackages() {
	local package
	local package_status
	local container_packages=(
		nginx nginx-common nginx-core nginx-full nginx-light nginx-extras
		nats-server postfix
	)

	for package in "${container_packages[@]}"; do
		package_status="$(dpkg-query -W -f='${db:Status-Abbrev}' "$package" 2>/dev/null || true)"
		if [[ "$package_status" == ii* ]]; then
			printf '%s\n' "$package"
		fi
	done
}

deploy.hostContainerCleanup.packagesForCleanup() {
	local package
	local has_postfix=0
	local -a packages=()

	mapfile -t packages < <(deploy.hostContainerCleanup.installedLegacyPackages)
	if deploy.hostContainerCleanup.isLocalSourceDeploy && [ "${#packages[@]}" -gt 0 ]; then
		if deploy.hostContainerCleanup.isPackageInstalled lite-nas; then
			packages+=(lite-nas)
		fi
		for package in "${packages[@]}"; do
			if [ "$package" = "postfix" ]; then
				has_postfix=1
				break
			fi
		done
		if [ "$has_postfix" -eq 1 ] && deploy.hostContainerCleanup.isPackageInstalled bsd-mailx; then
			packages+=(bsd-mailx)
		fi
	fi

	if [ "${#packages[@]}" -eq 0 ]; then
		return 0
	fi
	printf '%s\n' "${packages[@]}"
}

deploy.hostContainerCleanup.validateLiteNasRemovalPreservesConfig() {
	local package_path
	local conffile_paths

	conffile_paths="$(dpkg-query -W -f='${Conffiles}' lite-nas 2>/dev/null | awk 'NF {print $1}')"
	while IFS= read -r package_path; do
		case "$package_path" in
		/etc/*)
			if [ -d "$package_path" ] && [ ! -L "$package_path" ]; then
				continue
			fi
			if ! grep -Fqx -- "$package_path" <<<"$conffile_paths"; then
				log.error "LiteNAS owns non-conffile configuration $package_path; refusing local package removal."
				return 1
			fi
			;;
		esac
	done < <(dpkg-query -L lite-nas 2>/dev/null)
}

deploy.hostContainerCleanup.preflight() {
	local package
	local -a installed_packages=()

	if deploy.hostContainerCleanup.isUbuntuCore; then
		return 0
	fi

	mapfile -t installed_packages < <(deploy.hostContainerCleanup.packagesForCleanup)
	if [ "${#installed_packages[@]}" -eq 0 ]; then
		return 0
	fi

	if deploy.hostContainerCleanup.isLocalSourceDeploy; then
		for package in "${installed_packages[@]}"; do
			if [ "$package" = "lite-nas" ]; then
				deploy.hostContainerCleanup.validateLiteNasRemovalPreservesConfig || return 1
				break
			fi
		done
	fi

	deploy.hostContainerCleanup.validateRemovalPlan "${installed_packages[@]}"
}

deploy.hostContainerCleanup.removePackages() {
	deploy.hostContainerCleanup.validateRemovalPlan "$@" || return 1
	deploy.hostContainerCleanup.executeRemoval "$@"
}

deploy.hostContainerCleanup.stopLegacyServices() {
	local service
	for service in nginx.service nats-server.service postfix.service; do
		systemctl stop "$service" 2>/dev/null || true
	done
}

deploy.hostContainerCleanup.stopLocalMigrationServices() {
	local unit_file
	local service
	local unit_dir="$LITE_NAS_REPO_ROOT/configs/etc/systemd/system"
	local legacy_services=(
		lite-nas-service-watchdog.service
		lite-nas-log-analysis.socket
		nginx.service
		nats-server.service
		postfix.service
	)

	if ! deploy.hasUsableSystemd; then
		return 0
	fi
	for service in "${legacy_services[@]}"; do
		if systemctl is-active --quiet "$service"; then
			systemctl stop "$service" || return 1
		fi
	done
	for unit_file in "$unit_dir"/*.service; do
		[ -f "$unit_file" ] || continue
		if ! grep -Eq '^[[:space:]]*ExecStart=.*docker run([[:space:]]|$)' "$unit_file"; then
			continue
		fi
		service="${unit_file##*/}"
		# Template units have no runtime state until instantiated.
		[[ "$service" != *@.service ]] || continue
		if systemctl is-active --quiet "$service"; then
			systemctl stop "$service" || return 1
		fi
	done
}

deploy.hostContainerCleanup.schedulePackageRemoval() {
	local cleanup_unit
	if ! deploy.hasUsableSystemd || ! command -v systemd-run >/dev/null 2>&1; then
		log.warn "Could not defer legacy package removal until after dpkg finishes; packages remain installed."
		return 0
	fi

	cleanup_unit="lite-nas-legacy-host-package-cleanup-$(date +%s)"
	systemd-run --quiet --collect --unit="$cleanup_unit" --on-active=45s \
		--property=TimeoutStartSec=2h \
		/usr/bin/bash "$DEPLOY_HELPER_DIR/host-container-cleanup.sh" --remove-packages "$@"
}

deploy.hostContainerCleanup.removeLegacyPackages() {
	local package
	local removing_lite_nas=0
	local installed_packages=()

	if deploy.hostContainerCleanup.isUbuntuCore; then
		log.info "Skipping legacy host-package cleanup on Ubuntu Core."
		return 0
	fi

	mapfile -t installed_packages < <(deploy.hostContainerCleanup.packagesForCleanup)
	if [ "${#installed_packages[@]}" -eq 0 ]; then
		return 0
	fi

	if deploy.hostContainerCleanup.isLocalSourceDeploy; then
		for package in "${installed_packages[@]}"; do
			if [ "$package" = "lite-nas" ]; then
				removing_lite_nas=1
				deploy.hostContainerCleanup.validateLiteNasRemovalPreservesConfig || return 1
				break
			fi
		done
		deploy.hostContainerCleanup.validateRemovalPlan "${installed_packages[@]}" || return 1
		deploy.hostContainerCleanup.stopLegacyServices
		if [ "$removing_lite_nas" -eq 1 ]; then
			log.warn "Removing the installed LiteNAS package without purging for local source deployment."
		fi
		deploy.hostContainerCleanup.executeRemoval "${installed_packages[@]}"
		return $?
	fi

	if [ -n "${DPKG_MAINTSCRIPT_PACKAGE:-}" ]; then
		# Let the active dpkg transaction finish before asking APT to resolve removals.
		deploy.hostContainerCleanup.stopLegacyServices
		deploy.hostContainerCleanup.schedulePackageRemoval "${installed_packages[@]}"
		return $?
	fi

	deploy.hostContainerCleanup.validateRemovalPlan "${installed_packages[@]}" || return 1
	deploy.hostContainerCleanup.stopLegacyServices
	deploy.hostContainerCleanup.executeRemoval "${installed_packages[@]}"
}

deploy.hostContainerCleanup.removeLegacyAppArmorProfiles() {
	local profile
	local profile_path
	local legacy_profiles=(usr.sbin.nginx usr.lib.postfix.sbin)

	if deploy.hostContainerCleanup.isUbuntuCore; then
		return 0
	fi

	for profile in "${legacy_profiles[@]}"; do
		profile_path="$LITE_NAS_APPARMOR_TARGET_DIR/$profile"
		if [ -e "$profile_path" ] || [ -L "$profile_path" ]; then
			deploy.apparmor.unloadProfileFile "$profile_path" || return 1
			rm -f -- "$profile_path" || return 1
		fi
	done

	# A timestamped copy can still supply the retired host Postfix policy.
	for profile_path in "$LITE_NAS_APPARMOR_TARGET_DIR"/usr.lib.postfix.sbin.bak.*; do
		profile="${profile_path##*.}"
		[[ "$profile" =~ ^[0-9]{14}$ ]] || continue
		if [ -L "$profile_path" ] || [ ! -f "$profile_path" ] ||
			[ "$(deploy.apparmor.profileIdentity "$profile_path")" != '/usr/lib/postfix/sbin/*' ]; then
			log.error "Unexpected legacy Postfix policy file: $profile_path"
			return 1
		fi
		deploy.apparmor.unloadProfileFile "$profile_path" || return 1
		rm -f -- "$profile_path" || return 1
	done
}

deploy.hostContainerCleanup.run() {
	deploy.hostContainerCleanup.removeLegacyPackages || return 1
	deploy.hostContainerCleanup.removeLegacyAppArmorProfiles
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
	if [ "${1:-}" != "--remove-packages" ] || [ "$#" -lt 2 ]; then
		log.error "This helper only supports deferred legacy-package removal."
		exit 2
	fi
	shift
	deploy.hostContainerCleanup.removePackages "$@"
fi
