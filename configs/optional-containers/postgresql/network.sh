#!/usr/bin/env bash
set -euo pipefail

bundle="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
network=lite-nas-postgresql
bridge=br-ln-pg
subnet=172.30.85.0/28
gateway=172.30.85.1

# Adopt only the LiteNAS bridge with the expected isolation and addressing.
format='{{.Driver}}|{{.Internal}}|{{.EnableIPv6}}|{{index .Options "com.docker.network.bridge.name"}}|{{index .Options "com.docker.network.bridge.gateway_mode_ipv4"}}|{{index .Options "com.docker.network.bridge.enable_icc"}}|{{index .Labels "org.lite-nas.origin"}}|{{range .IPAM.Config}}{{.Subnet}}|{{.Gateway}}{{end}}'
expected="bridge|true|false|$bridge|nat|false|lite-nas|$subnet|$gateway"
create=0
if actual="$(docker network inspect --format "$format" "$network" 2>/dev/null)"; then
	if [[ "$actual" != "$expected" ]]; then
		printf 'Unexpected Docker network settings for %s.\n' "$network" >&2
		exit 1
	fi
else
	if ip link show dev "$bridge" >/dev/null 2>&1; then
		printf 'Bridge %s already exists outside %s.\n' "$bridge" "$network" >&2
		exit 1
	fi
	create=1
fi

# Apply the mandatory restrictions before creating a usable bridge.
nft -f "$bundle/clients.nft"
if ((create)); then
	docker network create --driver bridge --internal --ipv6=false \
		"--subnet=$subnet" "--gateway=$gateway" \
		"--opt=com.docker.network.bridge.name=$bridge" \
		--opt=com.docker.network.bridge.gateway_mode_ipv4=nat \
		--opt=com.docker.network.bridge.enable_icc=false \
		--label=org.lite-nas.origin=lite-nas -- "$network" >/dev/null
fi

# nftables cannot override a deny in UFW's separate input chain.
# Move only our own rules to the top, placing the database exception first.
allow=(allow in on "$bridge" from "$subnet" to "$gateway" port 5432 proto tcp comment 'LiteNAS private PostgreSQL')
deny=(deny in on "$bridge" comment 'LiteNAS PostgreSQL bridge host isolation')
ufw --force delete "${allow[@]}"
ufw --force delete "${deny[@]}"
ufw insert 1 "${deny[@]}"
ufw insert 1 "${allow[@]}"
