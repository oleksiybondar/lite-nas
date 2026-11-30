#!/usr/bin/env bash
set -euo pipefail

ENTRYPOINT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/lite-nas.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/entrypoint.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/usb-manager.sh"

deploy.entrypoint.run \
	"scripts/deploy-usb-manager.sh" "1" "usb-manager" \
	"build-usb-manager-binary.sh" "deploy.usbManager.requireTools" \
	"deploy.usbManager.deploy" "Deploying usb-manager service" \
	"usb-manager deployment completed." "$@"
