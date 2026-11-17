#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/build-binary.sh"

build.runGoBinaryScript "scripts/build-moments-media-processor-binary.sh" \
	"moments-media-processor" "$LITE_NAS_MOMENTS_MODULE/cmd/media-processor" \
	"moments-media-processor" "0" "0" "$@"
