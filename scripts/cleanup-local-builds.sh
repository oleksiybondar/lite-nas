#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"

preserve_path=""
if [ "$#" -gt 2 ]; then
	log.error "Usage: scripts/cleanup-local-builds.sh [--preserve PATH]"
	exit 64
fi
if [ "$#" -eq 1 ]; then
	if [ "$1" != "--preserve" ] || [ -z "${2:-}" ]; then
		log.error "Usage: scripts/cleanup-local-builds.sh [--preserve PATH]"
		exit 64
	fi
	preserve_path="$(realpath -m -- "$2")"
fi

build_dir="$LITE_NAS_REPO_ROOT/.build"
if [ -d "$build_dir" ]; then
	if [ -n "$preserve_path" ]; then
		find "$build_dir" -mindepth 1 \
			! -path "$preserve_path" \
			! -path "$preserve_path/*" \
			-exec rm -rf -- {} +
	else
		rm -rf -- "$build_dir"
	fi
fi

# Local Go builds use this repository cache by default. Leave caches selected
# through XDG_CACHE_HOME or GOCACHE alone because they may be shared by projects.
local_go_cache="$LITE_NAS_REPO_ROOT/.cache/lite-nas/go-build-$(id -u)"
if [ -d "$local_go_cache" ]; then
	rm -rf -- "$local_go_cache"
fi
legacy_go_cache="$LITE_NAS_REPO_ROOT/.cache/go-build"
if [ -d "$legacy_go_cache" ]; then
	rm -rf -- "$legacy_go_cache"
fi

log.info "Removed local LiteNAS build artifacts and Go build cache."
