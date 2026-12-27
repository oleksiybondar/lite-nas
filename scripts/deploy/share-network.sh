#!/usr/bin/env bash
set -euo pipefail

network=lite-nas-share
if ! docker network inspect "$network" >/dev/null 2>&1; then
	docker network create --driver=bridge --ipv6=false \
		--subnet=172.30.81.0/29 --gateway=172.30.81.1 \
		--opt=com.docker.network.bridge.name=br-ln-share \
		--opt=com.docker.network.bridge.enable_icc=true \
		--opt=com.docker.network.bridge.gateway_mode_ipv4=nat \
		--label=org.lite-nas.origin=lite-nas -- "$network" >/dev/null
fi

format='{{.Driver}}|{{.Internal}}|{{.EnableIPv6}}|{{index .Options "com.docker.network.bridge.name"}}|{{index .Options "com.docker.network.bridge.enable_icc"}}|{{index .Options "com.docker.network.bridge.gateway_mode_ipv4"}}|{{index .Labels "org.lite-nas.origin"}}|{{range .IPAM.Config}}{{.Subnet}}|{{.Gateway}}{{end}}'
if [ "$(docker network inspect --format "$format" "$network")" != 'bridge|false|false|br-ln-share|true|nat|lite-nas|172.30.81.0/29|172.30.81.1' ]; then
	printf 'Unexpected Docker network settings for %s.\n' "$network" >&2
	exit 1
fi

nft -f /etc/lite-nas/docker-networks/share.nft
