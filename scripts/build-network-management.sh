#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"
repo="$LITE_NAS_REPO_ROOT"
output="$(realpath -m "${1:-$repo/.build/network-management}")"
mkdir -p "$output"
build.prepareGoCache
build.goBinary "network management" "$repo/services/network-managers" "$output/network-managers" 0 "$(build.resolveTargetArch)"
(
	cd "$repo/apps/network-management"
	"$repo/node_modules/.bin/tsc" --noEmit --project tsconfig.json
	"$repo/node_modules/.bin/vite" build --outDir "$output/ui" --emptyOutDir
)
