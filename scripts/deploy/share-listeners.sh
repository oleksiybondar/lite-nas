#!/usr/bin/env bash
set -euo pipefail

protocol="$1"
runtime_dir="/run/lite-nas-$protocol-network"
case "$protocol" in
samba) port=445 ;;
nfs) port=2049 ;;
*) exit 2 ;;
esac

if [ "${2:-}" = tailnet-route ]; then
	# Add the return route inside this namespace so tailnet client IPs survive.
	for _ in {1..75}; do
		sandbox="$(docker inspect --format '{{.NetworkSettings.SandboxKey}}' "lite-nas-$protocol" 2>/dev/null || true)"
		if [[ "$sandbox" == /var/run/docker/netns/* && -e "$sandbox" ]] &&
			nsenter --net="$sandbox" -- ip -4 route replace 100.64.0.0/10 via 172.30.81.4 dev share0 2>/dev/null; then
			exit 0
		fi
		sleep 0.2
	done
	printf 'Could not add the tailnet return route in the %s namespace.\n' "$protocol" >&2
	exit 1
fi

if [ "$protocol" = samba ]; then
	# Read Samba's effective bind configuration, including its includes.
	testparm=(
		docker run --rm --network none --read-only --cap-drop=ALL
		--mount "type=bind,src=/etc/samba,dst=/etc/samba,readonly"
		--entrypoint /usr/bin/testparm "$SHARE_MANAGER_IMAGE" --suppress-prompt
		'--option=registry shares=no' '--option=lock directory=/run' '--option=cache directory=/run'
	)
	if [[ ! "$("${testparm[@]}" '--parameter-name=bind interfaces only' /etc/samba/smb.conf)" =~ ^[Yy][Ee][Ss]$ ]]; then
		printf 'Set explicit Samba host interfaces and bind interfaces only = yes before enabling the sharing bridge.\n' >&2
		exit 1
	fi
	read -r -a addresses <<<"$("${testparm[@]}" '--parameter-name=interfaces' /etc/samba/smb.conf)"
else
	# Keep the operator's configuration intact. Publish its configured host
	# address and give Ganesha a runtime copy bound to the private share IP.
	host_address="$(awk -F '[=;]' '/^[[:space:]]*[Bb]ind_[Aa]ddr[[:space:]]*=/ {gsub(/["[:space:]]/, "", $2); print $2}' /etc/ganesha/ganesha.conf)"
	if [[ -z "$host_address" || "$host_address" == *$'
'* ]]; then
		printf 'Set one explicit Bind_addr in /etc/ganesha/ganesha.conf before enabling the sharing bridge.\n' >&2
		exit 1
	fi
	addresses=("$host_address")
	sed -E 's/^[[:space:]]*[Bb]ind_[Aa]ddr[[:space:]]*=[^;]+;/    Bind_addr = 172.30.81.3;/' \
		/etc/ganesha/ganesha.conf >"$runtime_dir/ganesha.conf"
fi

publish=()
for address in "${addresses[@]}"; do
	if [[ "$address" == ::1 ]]; then
		publish+=("--publish=[::1]:$port:$port/tcp")
	elif [[ "$address" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ && "$address" != 0.0.0.0 ]]; then
		publish+=("--publish=$address:$port:$port/tcp")
	else
		printf 'Use explicit IPv4 host listener addresses or IPv6 loopback for %s: %s\n' "$protocol" "$address" >&2
		exit 1
	fi
done
if [ "${#publish[@]}" -eq 0 ]; then
	printf 'No configured host listener addresses for %s.\n' "$protocol" >&2
	exit 1
fi
printf 'SHARE_PUBLISH_ARGS="%s"\n' "${publish[*]}" >"$runtime_dir/listeners.env"
