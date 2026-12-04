#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
if [ "${1:-}" = --capture-dir ]; then
	if [ "$#" -ne 2 ] || [ -z "$2" ]; then
		printf '%s\n' 'Usage: migrate-nfs.sh --capture-dir NEW_DIRECTORY' >&2
		exit 64
	fi
	command -v exportfs >/dev/null
	command -v nfsconf >/dev/null
	umask 077
	capture_dir="$(realpath -m -- "$2")"
	mkdir -- "$capture_dir"
	trap 'rm -rf -- "$capture_dir"' EXIT
	LC_ALL=C exportfs -v >"$capture_dir/active-exports.txt"
	if ! grep -q '^/' "$capture_dir/active-exports.txt"; then
		printf '%s\n' 'No active exports found. Capture while the native server exports are still active.' >&2
		exit 1
	fi
	LC_ALL=C nfsconf --dump >"$capture_dir/nfs-settings.conf"
	for legacy_config in /etc/exports /etc/exports.d /etc/nfs.conf /etc/nfs.conf.d; do
		if [ -e "$legacy_config" ]; then
			cp -a -- "$legacy_config" "$capture_dir/"
		fi
	done
	trap - EXIT
	printf 'Captured active exports and effective NFS settings in %s\n' "$capture_dir"
	exit 0
fi
if [ -n "${LITE_NAS_NFS_MIGRATOR:-}" ]; then
	exec "$LITE_NAS_NFS_MIGRATOR" "$@"
fi
if ! command -v go >/dev/null; then
	printf '%s\n' 'Build cmd/migrate-nfs for this host and set LITE_NAS_NFS_MIGRATOR to its absolute path.' >&2
	exit 1
fi
build_dir="$(mktemp -d)"
trap 'rm -rf -- "$build_dir"' EXIT
go -C "$SCRIPT_DIR/../services/share-managers" build -o "$build_dir/migrate-nfs" ./cmd/migrate-nfs
"$build_dir/migrate-nfs" "$@"
