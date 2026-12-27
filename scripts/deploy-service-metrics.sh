#!/usr/bin/env bash
set -euo pipefail

ENTRYPOINT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/lite-nas.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/entrypoint.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/systemd-management-services.sh"

deploy.service-metrics.deploy() {
	deploy.systemdManagementServices.deploy "service-metrics" "$@"
}

deploy.entrypoint.run \
	"scripts/deploy-service-metrics.sh" \
	"1" \
	"service-metrics" \
	"build-service-metrics-binary.sh" \
	"deploy.systemdManagementServices.requireTools" \
	"deploy.service-metrics.deploy" \
	"Deploying service-metrics service" \
	"service-metrics deployment completed." \
	"$@"
