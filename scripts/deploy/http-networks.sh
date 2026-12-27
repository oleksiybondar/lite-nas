#!/usr/bin/env bash
set -euo pipefail

if [ "${1:-}" = --nginx-tailnet-route ]; then
	for _ in {1..75}; do
		sandbox="$(docker inspect --format '{{.NetworkSettings.SandboxKey}}' lite-nas-nginx 2>/dev/null || true)"
		if [[ "$sandbox" == /var/run/docker/netns/* && -e "$sandbox" ]] &&
			nsenter --net="$sandbox" -- ip -4 route replace 100.64.0.0/10 via 172.30.77.2 dev tail0 2>/dev/null; then
			exit 0
		fi
		sleep 0.2
	done
	printf 'Could not add the tailnet return route in the Nginx namespace.\n' >&2
	exit 1
fi

# Set up a fixed IPv4 Docker bridge and verify its ownership and settings.
prepare_bridge() {
	local network="$1" bridge="$2" subnet="$3" gateway="$4" mode="$5"
	local internal="$6"
	local options=(--driver=bridge --ipv6=false "--subnet=$subnet"
		"--opt=com.docker.network.bridge.name=$bridge"
		"--opt=com.docker.network.bridge.gateway_mode_ipv4=$mode"
		--label=org.lite-nas.origin=lite-nas)
	if [ "$internal" = true ]; then
		options+=(--internal)
	fi
	if ! docker network inspect "$network" >/dev/null 2>&1; then
		docker network create "${options[@]}" -- "$network" >/dev/null
	fi
	local format='{{.Driver}}|{{.Internal}}|{{.EnableIPv6}}|{{index .Options "com.docker.network.bridge.name"}}|{{index .Options "com.docker.network.bridge.gateway_mode_ipv4"}}|{{index .Labels "org.lite-nas.origin"}}|{{range .IPAM.Config}}{{.Subnet}}|{{json .Gateway}}{{end}}'
	local actual expected_gateway="\"$gateway\""
	if [ "$mode" = isolated ]; then
		expected_gateway='""'
	fi
	actual="$(docker network inspect --format "$format" "$network")"
	case "$actual" in
	"bridge|$internal|false|$bridge|$mode|lite-nas|$subnet|$expected_gateway") ;;
	'bridge|false|false|br-ln-mom-eg|nat|lite-nas|172.30.84.0/29|"172.30.84.1"')
		# The older Moments bridge is still usable: nftables blocks its routing.
		[ "$network" = lite-nas-moments-egress ] || return 1
		;;
	*)
		printf 'Unexpected Docker network settings for %s.\n' "$network" >&2
		return 1
		;;
	esac
}

# Parse the administrator-owned allowlist before modifying any network or rules.
origin_file=/etc/lite-nas/docker-networks/cloudflared-origins.conf
origin_nft=()
origin_iptables=()
if [[ -e "$origin_file" || -L "$origin_file" ]]; then
	if [[ ! -f "$origin_file" || ! -r "$origin_file" ]]; then
		printf '%s must be a readable regular file.\n' "$origin_file" >&2
		exit 1
	fi
	declare -A origin_macs=() origin_ports=()
	line_number=0
	while IFS= read -r line || [[ -n "$line" ]]; do
		line_number=$((line_number + 1))
		read -r ip port mac extra <<<"${line%%#*}"
		[[ -n "$ip" ]] || continue
		mac="${mac,,}"
		if [[ -n "$extra" || ! "$ip" =~ ^172\.30\.78\.([4-9]|[1-9][0-9]|1[0-9][0-9]|2[0-4][0-9]|25[0-4])$ ||
			! "$port" =~ ^[1-9][0-9]{0,4}$ || "$port" -gt 65535 ||
			! "$mac" =~ ^[0-9a-f][02468ace](:[0-9a-f]{2}){5}$ ||
			"$mac" == 00:00:00:00:00:00 || "$mac" == 02:4c:4e:54:00:02 ||
			"$mac" == 02:4c:4e:54:00:04 ]]; then
			printf 'Invalid Cloudflared origin in %s at line %d.\n' "$origin_file" "$line_number" >&2
			exit 1
		fi
		origin_key="$ip:$port"
		if [[ ${origin_macs[$ip]:-$mac} != "$mac" || -n ${origin_ports[$origin_key]+set} ]]; then
			printf 'Duplicate origin or inconsistent MAC in %s at line %d.\n' "$origin_file" "$line_number" >&2
			exit 1
		fi
		origin_macs[$ip]="$mac"
		origin_ports[$origin_key]=1
		origin_nft+=(
			"add element bridge lite_nas_http cloudflared_origins { $mac . $ip . $port }"
			"add element inet lite_nas_web_ingress cloudflared_origins { $ip . $port }"
		)
		origin_iptables+=(
			"-A LITENAS_TUNNEL_ORIGINS -i br-cloudflared -o br-cloudflared -s 172.30.78.3 -d $ip -p tcp --dport $port -m conntrack --ctstate NEW,ESTABLISHED --ctdir ORIGINAL -j ACCEPT"
			"-A LITENAS_TUNNEL_ORIGINS -i br-cloudflared -o br-cloudflared -s $ip -d 172.30.78.3 -p tcp --sport $port -m conntrack --ctstate ESTABLISHED --ctdir REPLY -j ACCEPT"
		)
	done <"$origin_file"
fi

prepare_bridge lite-nas-http br-ln-http 172.30.83.0/29 172.30.83.1 isolated true
prepare_bridge lite-nas-host br-ln-host 172.30.82.0/29 172.30.82.1 nat false
prepare_bridge lite-nas-moments-egress br-ln-mom-eg 172.30.84.0/29 172.30.84.1 nat true

tunnel_networks=/usr/libexec/lite-nas/configs/optional-containers/network.sh
"$tunnel_networks" cloudflared prepare
"$tunnel_networks" tailscale prepare

# The existing tunnel bridges disable Docker ICC. Permit only these same-bridge
# IPv4 paths ahead of Docker's drop. The nftables bridge still checks the peers.
if ! iptables -w -C FORWARD -j DOCKER-USER; then
	printf 'The existing tunnel bridges require the Docker iptables forwarding chain.\n' >&2
	exit 1
fi
# Replace both native sets together so removed entries stop matching immediately.
{
	cat /etc/lite-nas/docker-networks/http.nft || exit 1
	printf '\n%s\n' "${origin_nft[@]}"
} | nft -f -

{
	cat <<'IPTABLES'
*filter
:LITENAS_TUNNEL_ORIGINS - [0:0]
-F LITENAS_TUNNEL_ORIGINS
-A LITENAS_TUNNEL_ORIGINS -i br-cloudflared -o br-cloudflared -s 172.30.78.2 -d 172.30.78.3 -p tcp --dport 80 -m conntrack --ctstate NEW,ESTABLISHED -j ACCEPT
-A LITENAS_TUNNEL_ORIGINS -i br-cloudflared -o br-cloudflared -s 172.30.78.3 -d 172.30.78.2 -p tcp --sport 80 -m conntrack --ctstate ESTABLISHED -j ACCEPT
-A LITENAS_TUNNEL_ORIGINS -i br-tailscale -o br-tailscale -s 100.64.0.0/10 -d 172.30.77.3 -p tcp --dport 443 -m conntrack --ctstate NEW,ESTABLISHED -j ACCEPT
-A LITENAS_TUNNEL_ORIGINS -i br-tailscale -o br-tailscale -s 172.30.77.3 -d 100.64.0.0/10 -p tcp --sport 443 -m conntrack --ctstate ESTABLISHED -j ACCEPT
IPTABLES
	printf '%s\n' "${origin_iptables[@]}"
	printf 'COMMIT\n'
} | iptables-restore --wait --noflush
if ! iptables -w -C DOCKER-USER -j LITENAS_TUNNEL_ORIGINS; then
	iptables -w -I DOCKER-USER -j LITENAS_TUNNEL_ORIGINS
fi
