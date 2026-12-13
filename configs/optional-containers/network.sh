#!/usr/bin/env bash
set -euo pipefail

bundle="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
service="${1:-}"
operation="${2:-}"
case "$service" in
tailscale)
	network=tailscale-docker
	bridge=br-tailscale
	gateway=172.30.77.1
	container_ip=172.30.77.2
	table=tailscale_docker_host
	peer=100.64.0.0/10
	ports=22,443,445,2049
	;;
cloudflared)
	network=cloudflared-docker
	bridge=br-cloudflared
	gateway=172.30.78.1
	container_ip=172.30.78.2
	table=cloudflared_docker_host
	peer="$container_ip"
	destination="$gateway"
	ports=80
	;;
*) exit 2 ;;
esac
subnet="${gateway%.*}.0/24"

# Create or verify the Docker bridge without activating the tunnel or host rules.
prepare_bridge() {
	local expected actual
	if ! docker network inspect "$network" >/dev/null 2>&1; then
		local options_file="/etc/lite-nas/docker-networks/$service.args" option
		local -a network_options
		mapfile -t network_options <"$options_file"
		local -A seen_options=()
		for option in "${network_options[@]}"; do
			case "$option" in
			--driver=bridge | "--subnet=$subnet" | "--gateway=$gateway" | "--opt=com.docker.network.bridge.name=$bridge" | --opt=com.docker.network.bridge.enable_icc=false | --opt=com.docker.network.bridge.enable_ip_masquerade=true | --ipv6=false) ;;
			*)
				printf 'Invalid Docker network option in %s.\n' "$options_file" >&2
				exit 1
				;;
			esac
			seen_options["$option"]=1
		done
		if [[ ${#network_options[@]} != 7 || ${#seen_options[@]} != 7 ]]; then
			printf 'Incomplete or duplicate Docker network options in %s.\n' "$options_file" >&2
			exit 1
		fi
		docker network create "${network_options[@]}" --label org.lite-nas.origin=lite-nas -- "$network" >/dev/null
	fi
	expected="bridge $subnet $gateway $bridge false true false"
	actual="$(docker network inspect --format \
		'{{.Driver}} {{(index .IPAM.Config 0).Subnet}} {{(index .IPAM.Config 0).Gateway}} {{index .Options "com.docker.network.bridge.name"}} {{index .Options "com.docker.network.bridge.enable_icc"}} {{index .Options "com.docker.network.bridge.enable_ip_masquerade"}} {{.EnableIPv6}}' "$network")"
	[[ "$actual" == "$expected" ]] || {
		echo "Unexpected configuration for $network" >&2
		exit 1
	}
}

if [[ "$operation" == prepare ]]; then
	prepare_bridge
	exit 0
fi
if [[ "$service" == tailscale ]]; then
	destination="${HOST_IPV4:?}"
fi
rule=(in on "$bridge" from "$peer" to "$destination" port "$ports" proto tcp)

case "$operation" in
start)
	[[ "$HOST_UPLINK" =~ ^[[:alnum:]_.:-]+$ ]] || {
		echo "Configure the tunnel's host uplink before starting it." >&2
		exit 1
	}
	ip link show dev "$HOST_UPLINK" >/dev/null
	if [[ "$service" == cloudflared ]]; then
		token=/etc/cloudflared/token
		[[ -s "$token" && -f "$token" && ! -L "$token" && "${SERVICE_UID:-}" =~ ^[0-9]+$ ]]
		chown root:root "$token"
		chmod 0600 "$token"
		setfacl -m "u:$SERVICE_UID:r--" "$token"
	fi
	if [[ "$service" == tailscale ]]; then
		# nft also validates the address before any firewall rule is installed.
		[[ "$destination" =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]]
	fi
	prepare_bridge

	# Apply one atomic nftables transaction before allowing application traffic.
	{
		printf 'define UPLINK = "%s"\ndefine HOST_IPV4 = %s\n' "$HOST_UPLINK" "$destination"
		cat "$bundle/$service/host.nft"
	} | nft -f -
	if [[ "$service" == cloudflared ]]; then
		# Remove the previous bundled origin rule. The nft policy above already
		# limits the bridge to TCP 80, even if a stale UFW rule remains.
		LC_ALL=C ufw --force delete allow in on "$bridge" from "$peer" to "$destination" port 80,8081 proto tcp
	fi
	ufw insert 1 allow "${rule[@]}" comment "LiteNAS $1"
	if [[ "$service" == tailscale ]]; then
		ip -4 route add "$peer" via "$container_ip" dev "$bridge" proto 186
	elif [[ -d /etc/nginx/snippets ]]; then
		# Nginx can bind the origin only after the bridge gateway exists.
		for listener in "$bundle/cloudflared/"*-cloudflared-bridge.conf; do
			install -m 0644 "$listener" "/etc/nginx/snippets/${listener##*/}"
		done
		if systemctl is-active --quiet lite-nas-nginx.service; then
			docker exec lite-nas-nginx /usr/sbin/nginx -t
			systemctl --no-block reload lite-nas-nginx.service
		fi
	fi
	;;
stop)
	if [[ "$service" == tailscale ]]; then
		ip -4 route del "$peer" via "$container_ip" dev "$bridge" proto 186 2>/dev/null || true
	fi
	# Keep the dedicated firewall in place if its corresponding UFW rule
	# cannot be removed.
	ufw --force delete allow "${rule[@]}"
	nft destroy table inet "$table"
	;;
*) exit 2 ;;
esac
