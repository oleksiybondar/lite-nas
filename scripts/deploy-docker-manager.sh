#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/docker-manager.sh"

sudo.guard.requireRoot "scripts/deploy-docker-manager.sh"

binary="${1:-}"
if [ -z "$binary" ]; then
	temporary_dir="$(mktemp -d)"
	trap 'rm -rf "$temporary_dir"' EXIT
	"$SCRIPT_DIR/build-docker-manager-binary.sh" --output="$temporary_dir/docker-manager"
	binary="$temporary_dir/docker-manager"
fi
if [ ! -f /etc/nats-server.conf ] || ! grep -Fq 'include nats-server/authorization.conf' /etc/nats-server.conf; then
	log.error "Standalone Docker manager deployment requires the standard LiteNAS NATS configuration."
	exit 1
fi
install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/nats-server/authorization.conf" /etc/nats-server/authorization.conf
nats-server -t -c /etc/nats-server.conf
systemctl restart nats-server.service
deploy.dockerManager.deploy "$binary" 1
