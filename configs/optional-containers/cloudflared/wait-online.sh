#!/bin/bash

set -Eeuo pipefail

readonly CONTAINER="cloudflared"
readonly MAX_ATTEMPTS=30
readonly METRICS="127.0.0.1:20241"

echo "=== Waiting for Cloudflare tunnel readiness ==="

for ((attempt = 1; attempt <= MAX_ATTEMPTS; attempt++)); do

	if timeout 3s docker exec "$CONTAINER" \
		/usr/local/bin/cloudflared tunnel \
		--metrics "$METRICS" ready; then

		echo "Cloudflare tunnel is online."
		exit 0

	fi

	sleep 1
done

echo "ERROR: Cloudflare tunnel readiness timed out." >&2
exit 1
