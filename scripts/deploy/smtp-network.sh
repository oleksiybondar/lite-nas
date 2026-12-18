#!/usr/bin/env bash
set -euo pipefail

network=lite-nas-smtp
if ! docker network inspect "$network" >/dev/null 2>&1; then
	docker network create --driver=bridge --internal --ipv6=false \
		--subnet=172.30.79.0/29 --gateway=172.30.79.1 \
		--opt=com.docker.network.bridge.name=br-ln-smtp \
		--opt=com.docker.network.bridge.enable_icc=false \
		--opt=com.docker.network.bridge.gateway_mode_ipv4=nat \
		--label=org.lite-nas.origin=lite-nas -- "$network" >/dev/null
fi

format='{{.Driver}}|{{.Internal}}|{{.EnableIPv6}}|{{index .Options "com.docker.network.bridge.name"}}|{{index .Options "com.docker.network.bridge.enable_icc"}}|{{index .Options "com.docker.network.bridge.gateway_mode_ipv4"}}|{{index .Labels "org.lite-nas.origin"}}|{{range .IPAM.Config}}{{.Subnet}}|{{.Gateway}}{{end}}'
if [ "$(docker network inspect --format "$format" "$network")" != 'bridge|true|false|br-ln-smtp|false|nat|lite-nas|172.30.79.0/29|172.30.79.1' ]; then
	printf 'Unexpected Docker network settings for %s.\n' "$network" >&2
	exit 1
fi

# Limit the bridge to notifier submissions to the host relay and their replies.
nft -f - <<'NFT'
destroy table bridge lite_nas_smtp
destroy table inet lite_nas_smtp
table bridge lite_nas_smtp {
	chain forward {
		type filter hook forward priority filter; policy accept;
		meta ibrname "br-ln-smtp" counter drop
		meta obrname "br-ln-smtp" counter drop
	}
}
table inet lite_nas_smtp {
	chain input {
		type filter hook input priority filter; policy accept;
		iifname "br-ln-smtp" ip saddr { 172.30.79.2, 172.30.79.3 } ip daddr 172.30.79.1 tcp dport 25 ct state { new, established } counter accept
		iifname "br-ln-smtp" counter drop
	}
	chain output {
		type filter hook output priority filter; policy accept;
		oifname "br-ln-smtp" ip saddr 172.30.79.1 ip daddr { 172.30.79.2, 172.30.79.3 } tcp sport 25 ct state established accept
		oifname "br-ln-smtp" counter drop
	}
	chain forward {
		type filter hook forward priority filter; policy accept;
		iifname "br-ln-smtp" counter drop
		oifname "br-ln-smtp" counter drop
	}
}
NFT
