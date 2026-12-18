#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../helpers/common.sh"

sudo.guard.requireRoot "$0"
destination=/var/lib/lite-nas/performance-profiles
install -d -o root -g root -m 0755 "$destination"
for profile in 4gb 8gb 16gb; do
	for directory in systemd libexec; do
		install -d -o root -g root -m 0755 "$destination/$profile/$directory"
		for source in "$LITE_NAS_REPO_ROOT/configs/performance-profiles/$profile/$directory/"*; do
			target="$destination/$profile/$directory/${source##*/}"
			# Source deployments still contain image-version placeholders.
			deploy.installGeneratedFile "$target" 0644 packageVersion.renderImageUnit "$source"
			chown root:root "$target"
		done
	done
done
install -D -o root -g root -m 0755 \
	"$LITE_NAS_REPO_ROOT/scripts/runtime/set-lite-nas-performance-profile.sh" \
	/usr/sbin/set-lite-nas-performance-profile
