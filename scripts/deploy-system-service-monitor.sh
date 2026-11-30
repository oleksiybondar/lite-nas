#!/usr/bin/env bash
set -euo pipefail

ENTRYPOINT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/lite-nas.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/entrypoint.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/systemd-management-services.sh"

deploy.system-service-monitor.deploy() {
	deploy.systemdManagementServices.deploy "system-service-monitor" "$@"
}

deploy.entrypoint.run \
	"scripts/deploy-system-service-monitor.sh" \
	"1" \
	"system-service-monitor" \
	"build-system-service-monitor-binary.sh" \
	"deploy.systemdManagementServices.requireTools" \
	"deploy.system-service-monitor.deploy" \
	"Deploying system-service-monitor service" \
	"system-service-monitor deployment completed." \
	"$@"
