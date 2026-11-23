#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/zfs-manager.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/zfs-manager-ui.sh"

sudo.guard.requireRoot "scripts/deploy-zfs-manager.sh"

binary="${1:-}"
temporary_dir="$(mktemp -d)"
trap 'rm -rf "$temporary_dir"' EXIT
if [ -z "$binary" ]; then
	"$SCRIPT_DIR/build-zfs-manager-binary.sh" --output="$temporary_dir/zfs-manager"
	binary="$temporary_dir/zfs-manager"
fi
"$SCRIPT_DIR/build-zfs-manager-ui.sh" --output-dir="$temporary_dir/zfs-manager-ui"
if [ ! -f /etc/nats-server.conf ] || ! grep -Fq 'include nats-server/authorization.conf' /etc/nats-server.conf; then
	log.error "Standalone ZFS manager deployment requires the standard LiteNAS NATS configuration."
	exit 1
fi
install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/nats-server/authorization.conf" /etc/nats-server/authorization.conf
nats-server -t -c /etc/nats-server.conf
systemctl restart nats-server.service
deploy.zfsManagerUI.deploy "$temporary_dir/zfs-manager-ui"
deploy.zfsManager.deploy "$binary" 1
docker exec lite-nas-nginx nginx -t
systemctl reload lite-nas-nginx.service
