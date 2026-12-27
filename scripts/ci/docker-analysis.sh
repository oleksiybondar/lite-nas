#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../helpers/common.sh"

readonly HADOLINT_IMAGE="hadolint/hadolint:v2.15.1"
readonly TRIVY_IMAGE="aquasec/trivy:0.76.2"
readonly REPOSITORY_ROOT="$LITE_NAS_REPO_ROOT"
readonly TRIVY_CACHE="${TMPDIR:-/tmp}/lite-nas-trivy-cache-${UID}"

usage() {
	cat <<'MSG'
Usage:
  scripts/ci/docker-analysis.sh dockerfiles [PATH ...]
  scripts/ci/docker-analysis.sh images IMAGE_REF ...

Run Hadolint and Trivy Dockerfile checks, or scan built images for HIGH and
CRITICAL vulnerabilities and embedded secrets. Requires Docker with a running daemon.
MSG
}

require_docker() {
	log.requireCommand docker "Install Docker and start its daemon before running Docker analysis."
	docker info >/dev/null
}

analyze_dockerfiles() {
	local file=""
	local -a files=("$@")
	if [ "${#files[@]}" -eq 0 ]; then
		mapfile -t files < <(find "$REPOSITORY_ROOT/docker" -type f -name Dockerfile -print | sort)
	fi
	[ "${#files[@]}" -gt 0 ] || {
		log.info "No Dockerfiles to analyze."
		return 0
	}
	require_docker
	for file in "${files[@]}"; do
		case "$file" in
		/*) ;;
		*) file="$REPOSITORY_ROOT/$file" ;;
		esac
		[ -f "$file" ] || {
			log.error "Dockerfile does not exist: $file"
			return 1
		}
		log.info "Running Hadolint on ${file#"$REPOSITORY_ROOT"/}."
		docker run --rm -i "$HADOLINT_IMAGE" <"$file"
	done
	log.info "Running Trivy Dockerfile misconfiguration scan."
	docker run --rm \
		--volume "$REPOSITORY_ROOT:/workspace:ro" \
		--volume "$TRIVY_CACHE:/root/.cache" \
		"$TRIVY_IMAGE" config \
		--misconfig-scanners dockerfile \
		--severity HIGH,CRITICAL \
		--exit-code 1 \
		/workspace/docker
}

analyze_images() {
	local image=""
	[ "$#" -gt 0 ] || {
		log.error "At least one image reference is required."
		return 64
	}
	require_docker
	mkdir -p "$TRIVY_CACHE"
	for image in "$@"; do
		log.info "Scanning $image for HIGH and CRITICAL vulnerabilities."
		docker run --rm \
			--volume /var/run/docker.sock:/var/run/docker.sock \
			--volume "$TRIVY_CACHE:/root/.cache" \
			"$TRIVY_IMAGE" image \
			--image-src docker \
			--scanners vuln,secret \
			--severity HIGH,CRITICAL \
			--exit-code 1 \
			"$image"
	done
}

main() {
	local mode="${1:-}"
	if [ "$#" -gt 0 ]; then
		shift
	fi
	case "$mode" in
	dockerfiles) analyze_dockerfiles "$@" ;;
	images) analyze_images "$@" ;;
	-h | --help | "") usage ;;
	*)
		log.error "Unknown Docker analysis mode: $mode"
		usage >&2
		return 64
		;;
	esac
}

main "$@"
