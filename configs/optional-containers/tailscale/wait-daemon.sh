#!/bin/bash

set -Eeuo pipefail

echo "Waiting for containerized Tailscale daemon..."

for ((attempt = 1; attempt <= 30; attempt++)); do

	if /usr/bin/timeout 2s \
		/usr/bin/docker exec tailscaled \
		/usr/bin/tailscale \
		--socket=/run/tailscale/tailscaled.sock \
		status --json --peers=false >/dev/null 2>&1; then
		echo "Tailscale daemon is responsive."
		exit 0
	fi

	sleep 1
done

echo "ERROR: Tailscale daemon readiness check failed." >&2
exit 1
