#!/usr/bin/env bash
set -euo pipefail

case "${1:-}" in
"" | --prepare-only) ;;
*) exit 2 ;;
esac
declare -A role_bridges=()

# Refuse to attach NATS to a pre-existing bridge with different isolation settings.
format='{{.Driver}}|{{.Internal}}|{{index .Options "com.docker.network.bridge.gateway_mode_ipv4"}}|{{index .Options "com.docker.network.bridge.gateway_mode_ipv6"}}|{{index .Labels "org.lite-nas.origin"}}'
# Restricted bridges have a fixed interface name for the broker-only firewall.
restricted_format='{{.EnableIPv6}}|{{index .Options "com.docker.network.bridge.name"}}|{{index .Options "com.docker.network.bridge.enable_icc"}}'
for role in operational security ai monitoring auth moments cli; do
	network_name="lite-nas-$role"
	case "$role" in
	monitoring) bridge_name=br-ln-monitor ;;
	auth) bridge_name=br-ln-auth ;;
	moments) bridge_name=br-ln-moments ;;
	cli) bridge_name=br-ln-cli ;;
	*) bridge_name= ;;
	esac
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
		if [ -n "$bridge_name" ]; then
			network_options+=(--ipv6=false "--opt=com.docker.network.bridge.name=$bridge_name")
		fi
		docker network create "${network_options[@]}" -- "$network_name" >/dev/null
	fi
	if [ "$(docker network inspect --format "$format" "$network_name")" != "bridge|true|isolated|isolated|lite-nas" ]; then
		printf 'NATS cannot use Docker network %s without LiteNAS isolated bridge settings.\n' "$network_name" >&2
		exit 1
	fi
	if [ -n "$bridge_name" ]; then
		case "$(docker network inspect --format "$restricted_format" "$network_name")" in
		"false|$bridge_name|" | "false|$bridge_name|true") ;;
		*)
			printf 'NATS cannot use %s without the expected bridge settings.\n' "$network_name" >&2
			exit 1
			;;
		esac
	fi
	case "$role" in
	operational | security | ai)
		# Discover existing bridges without replacing them or changing their subnets.
		bridge_name="$(docker network inspect --format '{{with index .Options "com.docker.network.bridge.name"}}{{.}}{{else}}br-{{slice .Id 0 12}}{{end}}' "$network_name")"
		[[ "$bridge_name" =~ ^[[:alnum:]_.-]{1,15}$ ]]
		role_bridges["$role"]="$bridge_name"
		;;
	esac
done

# Bootstrap can prepare the networks while the old broker is still serving.
# Install the policy with the new broker's MAC addresses in ExecStartPre.
if [ "${1:-}" != --prepare-only ]; then
	{
		for role in operational security ai; do
			printf 'define %s_bridge = "%s"\n' "$role" "${role_bridges[$role]}"
		done
		cat /etc/lite-nas/docker-networks/nats-restricted.nft
	} | nft -f -
fi
