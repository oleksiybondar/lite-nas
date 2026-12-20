#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../helpers/common.sh"

sudo.guard.requireRoot "$0"
# Keep the defaults used by beta.181 manual migrations before profile selection
# replaces the old unit. Only the migrated service reads this optional link.
defaults=/etc/lite-nas/tailscale-standalone.env
if [[ -f /etc/lite-nas/tailscale-container.env && -f /etc/default/tailscaled &&
	! -e "$defaults" && ! -L "$defaults" && -f /etc/systemd/system/tailscaled.service ]] &&
	grep -Fxq 'EnvironmentFile=/etc/default/tailscaled' /etc/systemd/system/tailscaled.service; then
	ln -s /etc/default/tailscaled "$defaults"
fi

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
