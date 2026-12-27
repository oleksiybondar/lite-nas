#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../helpers/common.sh"

cd "$LITE_NAS_REPO_ROOT"

log.pushTask "Running admin-panel unit tests with coverage"
"$LITE_NAS_REPO_ROOT/scripts/test-admin-panel.sh" --with-coverage
log.popTask

log.pushTask "Running Moments unit tests with coverage"
npm --prefix apps/moments run test:unit:coverage
log.popTask

log.pushTask "Running file-explorer unit tests with coverage"
"$LITE_NAS_REPO_ROOT/scripts/test-file-explorer.sh" --with-coverage
log.popTask

log.pushTask "Running Docker Manager UI unit tests"
"$LITE_NAS_REPO_ROOT/scripts/test-docker-manager-ui.sh"
"$LITE_NAS_REPO_ROOT/scripts/test-zfs-manager-ui.sh"
"$LITE_NAS_REPO_ROOT/scripts/test-users-manager-ui.sh"
log.popTask

log.pushTask "Running Security Tasks UI unit tests"
"$LITE_NAS_REPO_ROOT/scripts/test-security-tasks-ui.sh"
log.popTask

log.pushTask "Running USBGuard UI unit tests"
"$LITE_NAS_REPO_ROOT/scripts/test-usbguard-ui.sh"
"$LITE_NAS_REPO_ROOT/scripts/test-backup-restore-ui.sh"
"$LITE_NAS_REPO_ROOT/scripts/test-automation-ui.sh"
log.popTask
