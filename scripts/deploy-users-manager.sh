#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/users-manager.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/users-manager-ui.sh"

sudo.guard.requireRoot "scripts/deploy-users-manager.sh"

binary="${1:-}"
temporary_dir="$(mktemp -d)"
trap 'rm -rf "$temporary_dir"' EXIT
if [ -z "$binary" ]; then
	"$SCRIPT_DIR/build-users-manager-binary.sh" --output="$temporary_dir/users-manager"
	binary="$temporary_dir/users-manager"
fi
"$SCRIPT_DIR/build-users-manager-ui.sh" --output-dir="$temporary_dir/users-manager-ui"
if [ ! -f /etc/nats-server.conf ] || ! grep -Fq 'include nats-server/authorization.conf' /etc/nats-server.conf; then
	log.error "Standalone Users Manager deployment requires the standard LiteNAS NATS configuration."
	exit 1
fi
install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/nats-server/authorization.conf" /etc/nats-server/authorization.conf
nats-server -t -c /etc/nats-server.conf
systemctl restart nats-server.service
nginx_profile_source="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/usr.sbin.nginx"
nginx_profile_target=/etc/apparmor.d/usr.sbin.nginx
apparmor_parser -Q -W -L "$temporary_dir" -I /etc/apparmor.d "$nginx_profile_source"
install -D -m 0644 "$nginx_profile_source" "$nginx_profile_target"
apparmor_parser -r -I /etc/apparmor.d "$nginx_profile_target"
deploy.usersManagerUI.deploy "$temporary_dir/users-manager-ui"
deploy.usersManager.deploy "$binary" 1
nginx -t
systemctl reload nginx.service
