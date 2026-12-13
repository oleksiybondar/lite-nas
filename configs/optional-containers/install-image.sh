#!/bin/bash
set -euo pipefail

# Runs only in the disposable installer container. Package scripts must not start daemons.
printf '#!/bin/sh\nexit 101\n' >/usr/sbin/policy-rc.d
chmod 0755 /usr/sbin/policy-rc.d
export DEBIAN_FRONTEND=noninteractive
apt-get update -o Acquire::Retries=3
apt-get upgrade -y
apt-get install -y --no-install-recommends ca-certificates curl

case "$1" in
tailscale)
	# shellcheck disable=SC1091
	. /etc/os-release
	curl -fsSL "https://pkgs.tailscale.com/stable/ubuntu/$VERSION_CODENAME.noarmor.gpg" \
		-o /usr/share/keyrings/tailscale-archive-keyring.gpg
	printf 'deb [signed-by=/usr/share/keyrings/tailscale-archive-keyring.gpg] https://pkgs.tailscale.com/stable/ubuntu %s main\n' \
		"$VERSION_CODENAME" >/etc/apt/sources.list.d/tailscale.list
	apt-get update -o Acquire::Retries=3
	apt-get install -y --no-install-recommends tailscale iproute2 iptables nftables
	cp -a /tmp/litenas-image/. /
	chmod 0755 /usr/local/sbin/entrypoint.sh
	install -d -m 0700 /var/lib/tailscale
	install -d -m 0750 /var/cache/tailscale
	install -d -m 0755 /run/tailscale
	;;
cloudflared)
	curl -fsSL https://pkg.cloudflare.com/cloudflare-main.gpg -o /usr/share/keyrings/cloudflare-main.gpg
	printf '%s\n' 'deb [signed-by=/usr/share/keyrings/cloudflare-main.gpg] https://pkg.cloudflare.com/cloudflared any main' \
		>/etc/apt/sources.list.d/cloudflared.list
	apt-get update -o Acquire::Retries=3
	apt-get install -y --no-install-recommends cloudflared
	test -x /usr/local/bin/cloudflared
	groupadd --gid 65532 cloudflared
	useradd --uid 65532 --gid cloudflared --no-create-home --shell /usr/sbin/nologin cloudflared
	install -d -m 0755 /etc/cloudflared
	;;
*) exit 2 ;;
esac

apt-get purge -y curl
apt-get clean
rm -rf /var/lib/apt/lists/* /tmp/litenas-image /tmp/install-lite-nas-image.sh /usr/sbin/policy-rc.d
passwd -l root
find / -xdev -type f \( -perm -4000 -o -perm -2000 \) -exec chmod a-s {} +
