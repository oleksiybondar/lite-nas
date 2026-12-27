#!/usr/bin/env bash
set -euo pipefail

ENTRYPOINT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/lite-nas.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/entrypoint.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/systemd-management-services.sh"

deploy.services-manager.deploy() {
	deploy.systemdManagementServices.deploy "services-manager" "$@"
}

deploy.entrypoint.run \
	"scripts/deploy-services-manager.sh" "1" "services-manager" \
	"build-services-manager-binary.sh" "deploy.systemdManagementServices.requireTools" \
	"deploy.services-manager.deploy" "Deploying services-manager service" \
	"services-manager deployment completed." "$@"
