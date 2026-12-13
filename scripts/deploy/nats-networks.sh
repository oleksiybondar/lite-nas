#!/usr/bin/env bash
set -euo pipefail

# Custom NATS configurations retain their host-network deployment.
if [ "${NATS_MANAGE_NETWORKS:-1}" = 0 ]; then exit 0; fi

# Refuse to attach NATS to a pre-existing bridge with different isolation settings.
format='{{.Driver}}|{{.Internal}}|{{index .Options "com.docker.network.bridge.gateway_mode_ipv4"}}|{{index .Options "com.docker.network.bridge.gateway_mode_ipv6"}}|{{index .Labels "org.lite-nas.origin"}}'
host_format='{{.Driver}}|{{.Internal}}|{{.EnableIPv6}}|{{index .Options "com.docker.network.bridge.gateway_mode_ipv4"}}|{{index .Options "com.docker.network.bridge.enable_icc"}}|{{index .Labels "org.lite-nas.origin"}}'
network_name=lite-nas-nats-host
if ! docker network inspect "$network_name" >/dev/null 2>&1; then
	options_file=/etc/lite-nas/docker-networks/nats-host.args
	mapfile -t host_options <"$options_file"
	docker network create "${host_options[@]}" -- "$network_name" >/dev/null
fi
if [ "$(docker network inspect --format "$host_format" "$network_name")" != "bridge|false|false|nat|false|lite-nas" ]; then
	printf 'NATS cannot use Docker network %s without LiteNAS host bridge settings.\n' "$network_name" >&2
	exit 1
fi

for role in operational security ai; do
	network_name="lite-nas-$role"
	if ! docker network inspect "$network_name" >/dev/null 2>&1; then
		options_file=/etc/lite-nas/docker-networks/nats.args
		mapfile -t network_options <"$options_file"
		declare -A seen_options=()
		for option in "${network_options[@]}"; do
			case "$option" in
			--driver=bridge | --internal | --opt=com.docker.network.bridge.gateway_mode_ipv[46]=isolated | --label=org.lite-nas.origin=lite-nas) ;;
			*)
				printf 'Invalid Docker network option in %s.\n' "$options_file" >&2
				exit 1
				;;
			esac
			seen_options["$option"]=1
		done
		if [[ ${#network_options[@]} != 5 || ${#seen_options[@]} != 5 ]]; then
			printf 'Incomplete or duplicate Docker network options in %s.\n' "$options_file" >&2
			exit 1
		fi
		docker network create "${network_options[@]}" -- "$network_name" >/dev/null
	fi
	if [ "$(docker network inspect --format "$format" "$network_name")" != "bridge|true|isolated|isolated|lite-nas" ]; then
		printf 'NATS cannot use Docker network %s without LiteNAS isolated bridge settings.\n' "$network_name" >&2
		exit 1
	fi
done
