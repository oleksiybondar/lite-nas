#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../helpers/common.sh"

usage() {
	cat <<'MSG'
Usage:
  containerized-service-migration.sh install --service NAME --archive PATH \
    --image-tag REF [--image-tag REF ...] [--stop-unit UNIT ...] \
    [--legacy-path PATH ...] [--dependency PACKAGE ...]
  containerized-service-migration.sh cleanup-dependencies --service NAME \
    [--dependency PACKAGE ...]

Load a service's prebuilt Docker images, stop old units, remove explicitly named
legacy runtime paths, and schedule safe removal of unused old APT dependencies.
MSG
}

fail() {
	log.error "$1"
	exit "${2:-64}"
}

valid_service_name() {
	[[ "$1" =~ ^[a-z0-9][a-z0-9-]{0,62}$ ]]
}

valid_package_name() {
	[[ "$1" =~ ^[a-z0-9][a-z0-9+.-]{0,127}$ ]]
}

valid_unit_name() {
	[[ "$1" =~ ^[A-Za-z0-9_.@:-]{1,200}$ ]]
}

valid_image_reference() {
	[[ "$1" =~ ^[A-Za-z0-9_][A-Za-z0-9_./:-]{0,254}$ ]]
}

legacy_runtime_path() {
	local candidate="$1"
	local canonical=""
	canonical="$(realpath -m -- "$candidate")" || return 1
	case "$canonical" in
	/usr/local/lib/lite-nas/* | /usr/share/lite-nas/* | /usr/libexec/lite-nas/*) ;;
	*) return 1 ;;
	esac
	[ "$canonical" != /usr/local/lib/lite-nas ] &&
		[ "$canonical" != /usr/share/lite-nas ] &&
		[ "$canonical" != /usr/libexec/lite-nas ] || return 1
	printf '%s\n' "$canonical"
}

is_installed_package() {
	local package="$1"
	[ "$(dpkg-query -W -f='${db:Status-Status}' "$package" 2>/dev/null || true)" = installed ]
}

cleanup_dependency() {
	local package="$1"
	local simulation=""
	local removal=""
	local -a removals=()
	if ! is_installed_package "$package"; then
		log.info "Old dependency is not installed: $package"
		return 0
	fi
	if apt-mark showmanual | grep -Fxq -- "$package"; then
		log.info "Keeping manually installed package: $package"
		return 0
	fi
	simulation="$(LC_ALL=C apt-get -s -o DPkg::Lock::Timeout=3600 --no-auto-remove purge "$package")" || {
		log.warn "Could not simulate removal of $package; leaving it installed."
		return 0
	}
	while IFS= read -r removal; do
		[ -n "$removal" ] && removals+=("$removal")
	done < <(sed -n 's/^\(Remv\|Purg\) \([^ ]*\).*/\2/p' <<<"$simulation")
	if [ "${#removals[@]}" -ne 1 ] || [ "${removals[0]:-}" != "$package" ]; then
		log.warn "Keeping $package because APT would also remove another package."
		return 0
	fi
	apt-get -y -o DPkg::Lock::Timeout=3600 --no-auto-remove purge "$package"
}

cleanup_dependencies() {
	local service="$1"
	shift
	local -a packages=()
	while [ "$#" -gt 0 ]; do
		case "$1" in
		--dependency)
			[ "$#" -ge 2 ] || fail "Missing value for --dependency"
			valid_package_name "$2" || fail "Invalid APT package name: $2"
			packages+=("$2")
			shift 2
			;;
		*) fail "Unknown cleanup option: $1" ;;
		esac
	done
	valid_service_name "$service" || fail "Invalid service name: $service"
	[ "${#packages[@]}" -gt 0 ] || return 0
	log.info "Checking old APT dependencies for containerized service $service."
	local package=""
	for package in "${packages[@]}"; do
		cleanup_dependency "$package"
	done
}

load_images() {
	local archive=""
	while [ "$#" -gt 0 ]; do
		case "$1" in
		--archive)
			[ "$#" -ge 2 ] || fail "Missing value for --archive"
			archive="$2"
			shift 2
			;;
		*) fail "Unknown image-load option: $1" ;;
		esac
	done
	[ -n "$archive" ] || fail "A compressed --archive is required."
	[ -f "$archive" ] || fail "Docker image archive is missing: $archive" 1
	archive="$(realpath -- "$archive")"
	log.requireCommand zstd "Install zstd and retry."
	set -o pipefail
	nice -n 19 ionice -c 3 zstd --decompress --single-thread --stdout --quiet -- "$archive" |
		nice -n 19 ionice -c 3 docker image load
}

install_images() {
	local service=""
	local archive=""
	local option=""
	local unit=""
	local old_path=""
	local canonical_path=""
	local dependency=""
	local cleanup_unit=""
	local -a cleanup_args=()
	local -a images=()
	local -a stop_units=()
	local -a legacy_paths=()
	local -a dependencies=()
	while [ "$#" -gt 0 ]; do
		option="$1"
		case "$option" in
		--service | --archive | --image-tag | --stop-unit | --legacy-path | --dependency)
			[ "$#" -ge 2 ] || fail "Missing value for $option"
			case "$option" in
			--service) service="$2" ;;
			--archive) archive="$2" ;;
			--image-tag)
				valid_image_reference "$2" || fail "Invalid Docker image reference: $2"
				images+=("$2")
				;;
			--stop-unit)
				valid_unit_name "$2" || fail "Invalid systemd unit name: $2"
				stop_units+=("$2")
				;;
			--legacy-path)
				[ "${2#/}" != "$2" ] || fail "Legacy paths must be absolute."
				canonical_path="$(legacy_runtime_path "$2")" || fail "Legacy path is outside the managed runtime directories: $2"
				legacy_paths+=("$canonical_path")
				;;
			--dependency)
				valid_package_name "$2" || fail "Invalid APT package name: $2"
				dependencies+=("$2")
				;;
			esac
			shift 2
			;;
		*) fail "Unknown install option: $option" ;;
		esac
	done
	valid_service_name "$service" || fail "A valid --service is required."
	[ -n "$archive" ] || fail "A compressed --archive is required."
	[ "${#images[@]}" -gt 0 ] || fail "At least one --image-tag is required."
	[ -f "$archive" ] || fail "Docker image archive is missing: $archive" 1
	archive="$(realpath -- "$archive")"
	log.requireCommand docker "Install Docker and retry."
	log.requireCommand zstd "Install zstd and retry."
	if deploy.hasUsableSystemd; then
		systemctl enable --now docker.service
	else
		docker info >/dev/null
	fi
	# zstd's single-thread mode bounds decompression to one CPU core; keep the
	# import synchronous so dependent services start only after Docker finishes.
	load_images --archive "$archive"
	docker image inspect "${images[@]}" >/dev/null
	deploy.refreshDockerAideRules
	for unit in "${stop_units[@]}"; do
		if deploy.hasUsableSystemd && systemctl is-active --quiet "$unit"; then
			systemctl stop "$unit"
		fi
	done
	for old_path in "${legacy_paths[@]}"; do
		if [ -e "$old_path" ] || [ -L "$old_path" ]; then
			log.info "Removing legacy runtime path $old_path."
			rm -rf -- "$old_path"
		fi
	done
	if [ "${#dependencies[@]}" -gt 0 ]; then
		if deploy.hasUsableSystemd; then
			cleanup_unit="lite-nas-container-dependency-cleanup-${service}-$(date +%s)"
			cleanup_args=(cleanup-dependencies --service "$service")
			for dependency in "${dependencies[@]}"; do
				cleanup_args+=(--dependency "$dependency")
			done
			systemd-run --quiet --collect --unit="$cleanup_unit" --on-active=45s \
				--property=TimeoutStartSec=2h \
				"$SCRIPT_DIR/containerized-service-migration.sh" "${cleanup_args[@]}"
		elif [ -z "${DPKG_MAINTSCRIPT_PACKAGE:-}" ]; then
			cleanup_args=(--service "$service")
			for dependency in "${dependencies[@]}"; do
				cleanup_args+=(--dependency "$dependency")
			done
			cleanup_dependencies "$service" "${cleanup_args[@]:1}"
		else
			log.warn "APT cleanup for $service was not scheduled because systemd is unavailable."
		fi
	fi
}

main() {
	local mode="${1:-}"
	shift || true
	case "$mode" in
	install) install_images "$@" ;;
	cleanup-dependencies)
		[ "$#" -ge 2 ] && [ "$1" = --service ] || fail "cleanup-dependencies requires --service NAME"
		local service="$2"
		shift 2
		cleanup_dependencies "$service" "$@"
		;;
	-h | --help | "") usage ;;
	*) fail "Unknown command: $mode" ;;
	esac
}

main "$@"
