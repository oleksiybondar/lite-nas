#!/usr/bin/env bash
set -euo pipefail

# The host can originate forwarding traffic, while other networks cannot route to the receiver.
syslog_uid="$(id -u syslog 2>/dev/null || printf 0)"
[[ "$syslog_uid" =~ ^[0-9]+$ ]]
sender_uids=0
if [ "$syslog_uid" != 0 ]; then sender_uids="0, $syslog_uid"; fi

nft -f - <<EOF
destroy table bridge lite_nas_log_analysis
destroy table inet lite_nas_log_analysis
table bridge lite_nas_log_analysis {
	chain forward {
		type filter hook forward priority filter; policy accept;
		meta ibrname "br-ln-logs" counter drop
		meta obrname "br-ln-logs" counter drop
	}
}
table inet lite_nas_log_analysis {
	chain output {
		type filter hook output priority filter; policy accept;
		oifname "br-ln-logs" ip saddr 172.30.80.1 ip daddr 172.30.80.2 tcp dport 1514 meta skuid { $sender_uids } accept
		ip daddr 172.30.80.2 tcp dport 1514 drop
		oifname "br-ln-logs" drop
	}
	chain input {
		type filter hook input priority filter; policy accept;
		iifname "br-ln-logs" ip saddr 172.30.80.2 ip daddr 172.30.80.1 tcp sport 1514 ct state established accept
		iifname "br-ln-logs" drop
	}
	chain forward {
		type filter hook forward priority filter; policy accept;
		iifname "br-ln-logs" drop
		oifname "br-ln-logs" drop
	}
}
EOF

network=lite-nas-logs
if ! docker network inspect "$network" >/dev/null 2>&1; then
	docker network create --driver=bridge --internal --ipv6=false \
		--subnet=172.30.80.0/29 --gateway=172.30.80.1 \
		--opt=com.docker.network.bridge.name=br-ln-logs \
		--opt=com.docker.network.bridge.enable_icc=false \
		--opt=com.docker.network.bridge.gateway_mode_ipv4=nat \
		--label=org.lite-nas.origin=lite-nas -- "$network" >/dev/null
fi

format='{{.Driver}}|{{.Internal}}|{{.EnableIPv6}}|{{index .Options "com.docker.network.bridge.name"}}|{{index .Options "com.docker.network.bridge.enable_icc"}}|{{index .Options "com.docker.network.bridge.gateway_mode_ipv4"}}|{{index .Labels "org.lite-nas.origin"}}|{{range .IPAM.Config}}{{.Subnet}}|{{.Gateway}}{{end}}'
if [ "$(docker network inspect --format "$format" "$network")" != 'bridge|true|false|br-ln-logs|false|nat|lite-nas|172.30.80.0/29|172.30.80.1' ]; then
	printf 'Unexpected Docker network settings for %s.\n' "$network" >&2
	exit 1
fi
