#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/containerized-go-service.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/infrastructure-containers.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/network-management.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/nginx.sh"

sudo.guard.requireRoot "scripts/deploy-network-management.sh"
deploy.containerizedGoService.requireTools

repo="$LITE_NAS_REPO_ROOT"
artifact="$(realpath "${1:-$repo/.build/network-management}")"
if [[ ! -x "$artifact/network-managers" || ! -f "$artifact/ui/index.html" || ! -d "$artifact/ui/assets" ]]; then
	log.error "Run scripts/build-network-management.sh before deploying."
	exit 1
fi
if ! grep -Fq 'include nats-server/authorization.conf' /etc/nats-server.conf; then
	log.error "Network management requires the standard LiteNAS NATS configuration."
	exit 1
fi

authorization=/etc/nats-server/authorization.conf
for subject in network-manager.rpc.routes firewall-manager.rpc.rules; do
	if [ "$(grep -Fc "\"$subject\"" "$authorization" || true)" -lt 2 ]; then
		log.error "NATS authorization must permit manager subscriptions and gateway publication for $subject. Install the updated LiteNAS NATS configuration first."
		exit 1
	fi
done
deploy.infrastructure.validateNatsConfig "$(id -u nats):$(id -g nats)"
deploy.networkManagement.installServices "$artifact/network-managers"
"$SCRIPT_DIR/rotate-auth-token-certificates.sh" --if-missing

deploy.networkManagement.installUI "$artifact/ui"
deploy.containerizedGoService.installProfile usr.libexec.lite-nas.nginx-container
deploy.nginx.validateConfig
systemctl reload lite-nas-nginx.service

deploy.networkManagement.startServices
