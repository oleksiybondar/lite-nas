#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/build.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/moments-image.sh"

package_arch="$(build.resolveTargetArch)"
output_dir="$LITE_NAS_REPO_ROOT/.build/moments-model-images/linux-$package_arch"
package_version="${LITE_NAS_PACKAGE_VERSION:-}"

usage() {
	cat <<'MSG'
Usage: scripts/build-moments-model-images.sh [--package-arch=amd64|arm64] [--version=VERSION] [--output-dir=PATH]

Builds the Ubuntu 26.04 shared Python/ONNX base, then its captions and vectors
children for one target architecture. Exports all three tagged images in one
compressed archive with shared layers stored once.
MSG
}

while [ "$#" -gt 0 ]; do
	case "$1" in
	--package-arch=*) package_arch="${1#*=}" ;;
	--version=*) package_version="${1#*=}" ;;
	--output-dir=*) output_dir="${1#*=}" ;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		log.error "Unknown option: $1"
		usage >&2
		exit 64
		;;
	esac
	shift
done

case "$package_arch" in
amd64 | arm64) ;;
*)
	log.error "Unsupported package architecture: $package_arch"
	exit 64
	;;
esac

if [ "${output_dir#/}" = "$output_dir" ]; then
	output_dir="$LITE_NAS_REPO_ROOT/$output_dir"
fi

log.requireCommand docker "Install Docker with a running daemon and retry."
log.requireCommand zstd "Install zstd and retry."
if [ -z "$package_version" ]; then
	package_version="$(packageVersion.localAlpha)"
fi
mkdir -p "$output_dir"
docker_arch="$package_arch"
base_image_tag="$(moments.imageTag "$package_version" models-base)"
staging_base_image_tag="lite-nas/moments-models-base:1.0.0"
captions_image_tag="$(moments.imageTag "$package_version" captions)"
vectors_image_tag="$(moments.imageTag "$package_version" vectors)"
archive_path="$output_dir/moments-model-images-$package_arch.tar.zst"
temporary_tar="$(mktemp "$output_dir/moments-model-images-$package_arch.XXXXXX.tar")"
trap 'rm -f -- "$temporary_tar"' EXIT

docker buildx build \
	--file "$LITE_NAS_REPO_ROOT/docker/moments-models-base/Dockerfile" \
	--platform "linux/$docker_arch" \
	--build-arg "LITE_NAS_IMAGE_VERSION=$package_version" \
	--tag "$base_image_tag" \
	--tag "$staging_base_image_tag" \
	--load \
	"$LITE_NAS_REPO_ROOT/services/moments"

for model_service in captions vectors; do
	docker buildx build \
		--file "$LITE_NAS_REPO_ROOT/docker/moments-$model_service/Dockerfile" \
		--build-context "moments-base:1.0.0=docker-image://$staging_base_image_tag" \
		--platform "linux/$docker_arch" \
		--build-arg "LITE_NAS_IMAGE_VERSION=$package_version" \
		--tag "$(moments.imageTag "$package_version" "$model_service")" \
		--load \
		"$LITE_NAS_REPO_ROOT/services/moments"
done

if [ "${LITE_NAS_DOCKER_SECURITY_SCAN:-0}" = "1" ]; then
	"$LITE_NAS_REPO_ROOT/scripts/ci/docker-analysis.sh" images \
		"$base_image_tag" "$captions_image_tag" "$vectors_image_tag"
fi

docker image save --output "$temporary_tar" "$base_image_tag" "$captions_image_tag" "$vectors_image_tag"
zstd --quiet --threads=0 --ultra -22 --force --output="$archive_path" "$temporary_tar"
log.info "Built base, captions, and vectors images and wrote $archive_path"
