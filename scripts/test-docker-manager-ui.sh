#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
npm --prefix "$SCRIPT_DIR/../apps/docker-manager" run test:unit
