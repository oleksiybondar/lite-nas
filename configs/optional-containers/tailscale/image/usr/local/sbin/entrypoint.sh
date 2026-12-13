#!/bin/bash

set -Eeuo pipefail

umask 0077

STATE_DIR="/var/lib/tailscale"
CACHE_DIR="/var/cache/tailscale"
RUNTIME_DIR="/run/tailscale"
STATE_FILE="${STATE_DIR}/tailscaled.state"
SOCKET="${RUNTIME_DIR}/tailscaled.sock"
PORT="${PORT:-41641}"

fail() {
	echo "ERROR: $*" >&2
	exit 1
}

# ============================================================
# 01. Validate runtime environment
# ============================================================

echo "=== Validating runtime environment ==="

[[ "$(id -u)" -eq 0 ]] ||
	fail "Root privileges required"

[[ -c /dev/net/tun ]] ||
	fail "TUN device unavailable"

# ============================================================
# 02. Validate mounted storage
# ============================================================

echo "=== Validating storage mounts ==="

for directory in \
	"$STATE_DIR" \
	"$CACHE_DIR" \
	"$RUNTIME_DIR" \
	/tmp \
	/var/tmp; do
	mountpoint -q "$directory" ||
		fail "$directory is not mounted"

	[[ -w "$directory" ]] ||
		fail "$directory is not writable"
done

if [[ -e "$STATE_FILE" ]]; then
	[[ -f "$STATE_FILE" && ! -L "$STATE_FILE" && "$(stat -c '%a:%u:%g' "$STATE_FILE")" == "600:0:0" ]] ||
		fail "Invalid Tailscale state file or permissions"
fi

# ============================================================
# 03. Validate network configuration
# ============================================================

echo "=== Validating network configuration ==="

ip link show eth0 >/dev/null ||
	fail "Container network interface unavailable"

[[ "$(cat /proc/sys/net/ipv4/ip_forward)" == "1" ]] ||
	fail "IPv4 forwarding is disabled"

# ============================================================
# 04. Initialize firewall
# ============================================================

echo "=== Validating nftables configuration ==="

firewall_rules() {
	printf 'define HOST_IP = %s\n' "$HOST_IPV4"
	cat /etc/nftables.d/{00-definitions,10-filter,20-nat}.nft
}

[[ "${HOST_IPV4:-}" =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]] ||
	fail "Invalid host IPv4 address"

firewall_rules | nft --check --file - ||
	fail "Invalid nftables configuration"

echo "=== Activating nftables firewall ==="

firewall_rules | nft --file - ||
	fail "Firewall initialization failed"

nft list table inet ts_container_filter >/dev/null ||
	fail "Filtering table unavailable"

nft list table ip ts_container_nat >/dev/null ||
	fail "NAT table unavailable"

# ============================================================
# 05. Start Tailscale
# ============================================================

echo "=== Starting Tailscale daemon ==="

exec /usr/sbin/tailscaled \
	--state="$STATE_FILE" \
	--socket="$SOCKET" \
	--tun=tailscale0 \
	--port="$PORT" \
	"$@"
