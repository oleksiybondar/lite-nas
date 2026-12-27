#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"

usage() {
	cat <<'MSG'
Usage: scripts/build-share-managers.sh [--output-dir PATH]

Builds the Samba and NFS managers, their shared launcher, and the host source broker.
Defaults to .build/share-managers/linux-<arch>.
MSG
}

args.parse "$@"
if ! args.assertKnown output-dir h help; then
	usage >&2
	exit 64
fi
if args.has h || args.has help; then
	usage
	exit 0
fi
log.requireCommand go "Install Go and retry."
arch="$(build.resolveTargetArch)"
output_dir="$LITE_NAS_REPO_ROOT/.build/share-managers/linux-$arch"
if args.has output-dir; then
	output_dir="$(args.require_arg output-dir)"
fi
mkdir -p "$output_dir"
output_dir="$(cd "$output_dir" && pwd)"
build.prepareGoCache
for binary in share-container samba-manager nfs-manager share-sources; do
	build.goBinary "$binary" "$LITE_NAS_REPO_ROOT/services/share-managers/cmd/$binary" "$output_dir/$binary" 0 "$arch"
done
