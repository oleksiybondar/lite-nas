#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../helpers/common.sh"

cd "$LITE_NAS_REPO_ROOT"

log.pushTask "Testing Docker image AIDE rule generation"
python3 scripts/ci/test_refresh_docker_aide_rules.py
log.popTask

log.pushTask "Testing systemd unit-file control helpers"
python3 scripts/deploy/test_systemd_polkit_rules.py
python3 scripts/deploy/test_systemd_unit_file_control.py
log.popTask

log.pushTask "Running Moments caption worker unit tests"
python3 -m unittest discover -s services/moments -p '*_test.py'
log.popTask

log.pushTask "Running Python test suite"
"$LITE_NAS_REPO_ROOT/scripts/test-python.sh" "$@"
log.popTask
