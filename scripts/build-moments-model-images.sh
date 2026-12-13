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

Builds internal Go and Python bases, then the Moments API, media processor,
captions, vectors, and translate service images for one target architecture.
Exports only service images in one compressed archive.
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
base_image_tag="lite-nas/moments-models-base:1.0.0"
pytorch_image_tag="lite-nas/moments-models-pytorch:1.0.0"
go_base_image_tag="lite-nas/lite-nas-base:1.0.0"
api_image_tag="$(moments.imageTag "$package_version" api)"
processor_image_tag="$(moments.imageTag "$package_version" media-processor)"
captions_image_tag="$(moments.imageTag "$package_version" captions)"
vectors_image_tag="$(moments.imageTag "$package_version" vectors)"
translate_image_tag="$(moments.imageTag "$package_version" translate)"
archive_path="$output_dir/moments-model-images-$package_arch.tar.zst"
temporary_tar="$(mktemp "$output_dir/moments-model-images-$package_arch.XXXXXX.tar")"
go_context="$(mktemp -d "$output_dir/moments-go-context-$package_arch.XXXXXX")"
trap 'rm -f -- "$temporary_tar"; rm -rf -- "$go_context"' EXIT

GOARCH="$package_arch" "$LITE_NAS_REPO_ROOT/scripts/build-moments-binary.sh" --output="$go_context/moments"
GOARCH="$package_arch" "$LITE_NAS_REPO_ROOT/scripts/build-moments-media-processor-binary.sh" --output="$go_context/moments-media-processor"

docker build \
	--force-rm \
	--file "$LITE_NAS_REPO_ROOT/docker/lite-nas-base/Dockerfile" \
	--platform "linux/$docker_arch" \
	--build-arg "LITE_NAS_IMAGE_VERSION=$package_version" \
	--tag "$go_base_image_tag" \
	"$LITE_NAS_REPO_ROOT/docker/lite-nas-base"

for go_service in moments moments-media-processor; do
	case "$go_service" in
	moments) go_image_tag="$api_image_tag" ;;
	moments-media-processor) go_image_tag="$processor_image_tag" ;;
	esac
	docker build \
		--force-rm \
		--file "$LITE_NAS_REPO_ROOT/docker/$go_service/Dockerfile" \
		--platform "linux/$docker_arch" \
		--build-arg "LITE_NAS_IMAGE_VERSION=$package_version" \
		--tag "$go_image_tag" \
		"$go_context"
done

docker build \
	--force-rm \
	--file "$LITE_NAS_REPO_ROOT/docker/moments-models-base/Dockerfile" \
	--platform "linux/$docker_arch" \
	--build-arg "LITE_NAS_IMAGE_VERSION=$package_version" \
	--tag "$base_image_tag" \
	"$LITE_NAS_REPO_ROOT/services/moments"

docker build \
	--force-rm \
	--file "$LITE_NAS_REPO_ROOT/docker/moments-models-pytorch/Dockerfile" \
	--platform "linux/$docker_arch" \
	--build-arg "LITE_NAS_IMAGE_VERSION=$package_version" \
	--tag "$pytorch_image_tag" \
	"$LITE_NAS_REPO_ROOT/services/moments"

for model_service in captions vectors translate; do
	docker build \
		--force-rm \
		--file "$LITE_NAS_REPO_ROOT/docker/moments-$model_service/Dockerfile" \
		--platform "linux/$docker_arch" \
		--build-arg "LITE_NAS_IMAGE_VERSION=$package_version" \
		--tag "$(moments.imageTag "$package_version" "$model_service")" \
		"$LITE_NAS_REPO_ROOT/services/moments"
done

if [ "${LITE_NAS_DOCKER_SECURITY_SCAN:-0}" = "1" ]; then
	"$LITE_NAS_REPO_ROOT/scripts/ci/docker-analysis.sh" images \
		"$go_base_image_tag" "$api_image_tag" "$processor_image_tag" \
		"$base_image_tag" "$pytorch_image_tag" "$captions_image_tag" "$vectors_image_tag" "$translate_image_tag"
fi

# Keep intermediate base tags local only; the child images retain their layers.
docker image rm "$go_base_image_tag" "$base_image_tag" "$pytorch_image_tag"
docker image save --output "$temporary_tar" "$api_image_tag" "$processor_image_tag" \
	"$captions_image_tag" "$vectors_image_tag" "$translate_image_tag"
zstd --quiet --threads=0 --ultra -22 --force -o "$archive_path" "$temporary_tar"
for image_tag in \
	"$api_image_tag" \
	"$processor_image_tag" \
	"$captions_image_tag" \
	"$vectors_image_tag" \
	"$translate_image_tag"; do
	if ! docker image rm -- "$image_tag" >/dev/null; then
		log.info "Keeping exported image in the local store because a container is using it: $image_tag"
	fi
done
log.info "Built Moments API, media processor, captions, vectors, and translate images and wrote $archive_path"
