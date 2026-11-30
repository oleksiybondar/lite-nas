#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/lite-nas.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/file-service.sh"

source_binary=""
writer_binary=""
temporary_paths=()
trap 'rm -f -- "${temporary_paths[@]}"' EXIT
should_start=1
should_bootstrap=1
while [ "$#" -gt 0 ]; do
	case "$1" in
	--binary)
		if [ -z "${2:-}" ] || [[ "$2" == -* ]]; then
			printf '%s\n' 'Missing or invalid value for --binary' >&2
			exit 2
		fi
		source_binary="$2"
		shift 2
		;;
	--writer-binary)
		if [ -z "${2:-}" ] || [[ "$2" == -* ]]; then
			printf '%s\n' 'Missing or invalid value for --writer-binary' >&2
			exit 2
		fi
		writer_binary="$2"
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
		printf '%s\n' 'Usage: scripts/deploy-file-service.sh [--binary PATH] [--writer-binary PATH] [--no-start] [--skip-bootstrap]'
		exit 0
		;;
	*)
		printf 'Unknown option: %s\n' "$1" >&2
		exit 2
		;;
	esac
done
sudo.guard.requireRoot "scripts/deploy-file-service.sh"
if [ "$should_bootstrap" = "1" ]; then
	deploy.liteNAS.bootstrap 1
fi
if [ -z "$source_binary" ]; then
	source_binary="$(mktemp)"
	temporary_paths+=("$source_binary")
	"$SCRIPT_DIR/build-file-service-binary.sh" --output="$source_binary"
fi
if [ -z "$writer_binary" ]; then
	writer_binary="$(mktemp)"
	temporary_paths+=("$writer_binary")
	"$SCRIPT_DIR/build-file-writer-binary.sh" --output="$writer_binary"
fi
deploy.fileService.deploy "$source_binary" "$should_start" "" "$writer_binary"
