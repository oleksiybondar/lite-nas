#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/lite-nas.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/moments.sh"

binary_path=""
assets_source=""
model_images_archive=""
should_start=1
should_bootstrap=1

usage() {
	cat <<'MSG'
Usage: scripts/deploy-moments.sh [--binary PATH] [--assets-source PATH] [--model-images PATH] [--no-start] [--skip-bootstrap]
MSG
}

while [ "$#" -gt 0 ]; do
	case "$1" in
	--binary | --assets-source | --model-images)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for $1"
			exit 2
		fi
		case "$1" in
		--binary) binary_path="$2" ;;
		--assets-source) assets_source="$2" ;;
		--model-images) model_images_archive="$2" ;;
		esac
		shift 2
		;;
	--no-start)
		should_start=0
		shift
		;;
	--skip-bootstrap)
		should_bootstrap=0
		shift
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		log.error "Unknown option: $1"
		usage >&2
		exit 2
		;;
	esac
done

sudo.guard.requireRoot "scripts/deploy-moments.sh"

if [ -z "$binary_path" ]; then
	# Vite replaces its asset output directory, so keep the Go binary outside it.
	binary_path="$LITE_NAS_REPO_ROOT/.build/moments-binary/moments"
	"$SCRIPT_DIR/build-moments-binary.sh" --output="$binary_path"
fi
if [ -z "$assets_source" ]; then
	assets_source="$LITE_NAS_REPO_ROOT/.build/moments"
	"$SCRIPT_DIR/build-moments.sh" --output-dir="$assets_source"
fi
if [ -z "$model_images_archive" ]; then
	model_images_dir="$LITE_NAS_REPO_ROOT/.build/moments-model-images/linux-$(go env GOARCH)"
	package_version="${LITE_NAS_PACKAGE_VERSION:-$(packageVersion.localAlpha)}"
	"$SCRIPT_DIR/build-moments-model-images.sh" --package-arch="$(go env GOARCH)" --version="$package_version" --output-dir="$model_images_dir"
	model_images_archive="$model_images_dir/moments-model-images-$(go env GOARCH).tar.zst"
fi
package_version="${LITE_NAS_PACKAGE_VERSION:-${package_version:-$(packageVersion.localAlpha)}}"
captions_image_tag="$(moments.imageTag "$package_version" captions)"
vectors_image_tag="$(moments.imageTag "$package_version" vectors)"
translate_image_tag="$(moments.imageTag "$package_version" translate)"
if [ ! -f "$binary_path" ] || [ ! -f "$assets_source/index.html" ] || [ ! -d "$assets_source/assets" ]; then
	log.error "Missing Moments binary or frontend assets."
	exit 1
fi

if [ "$should_bootstrap" -eq 1 ]; then
	deploy.liteNAS.bootstrap 1
fi

deploy.moments.deploy "$binary_path" "$assets_source" "$should_start" \
	"$model_images_archive" "$captions_image_tag" "$vectors_image_tag" "$translate_image_tag"
log.info "Moments deployment completed."
