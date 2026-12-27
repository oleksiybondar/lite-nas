#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"

readonly LITE_NAS_UFW_DEFAULT_SOURCE="${LITE_NAS_UFW_DEFAULT_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/default/ufw}"
readonly LITE_NAS_UFW_DEFAULT_TARGET="${LITE_NAS_UFW_DEFAULT_TARGET:-/etc/default/ufw}"
readonly LITE_NAS_UFW_CONF_SOURCE="${LITE_NAS_UFW_CONF_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/ufw/ufw.conf}"
readonly LITE_NAS_UFW_CONF_TARGET="${LITE_NAS_UFW_CONF_TARGET:-/etc/ufw/ufw.conf}"

deploy.ufw.requireTools() {
	local tool
	local tools=(
		install
	)

	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required firewall tooling and retry."
	done
}

deploy.ufw.installConfig() {
	if [ ! -f "$LITE_NAS_UFW_DEFAULT_SOURCE" ]; then
		log.error "Missing UFW default config source: $LITE_NAS_UFW_DEFAULT_SOURCE"
		exit 1
	fi

	if [ ! -f "$LITE_NAS_UFW_CONF_SOURCE" ]; then
		log.error "Missing UFW runtime config source: $LITE_NAS_UFW_CONF_SOURCE"
		exit 1
	fi

	install -d -m 0755 /etc/default /etc/ufw
	install -m 0644 "$LITE_NAS_UFW_DEFAULT_SOURCE" "$LITE_NAS_UFW_DEFAULT_TARGET"
	install -m 0644 "$LITE_NAS_UFW_CONF_SOURCE" "$LITE_NAS_UFW_CONF_TARGET"
}

deploy.ufw.applyPolicy() {
	log.requireCommand "ufw" "Install UFW and retry."
	log.pushTask "Applying LiteNAS UFW policy"
	# Keep the allow list extensible through explicit rules before the default policy.
	ufw default deny incoming
	ufw default deny routed
	ufw default allow outgoing
	ufw insert 1 deny in on docker0 comment 'LiteNAS default bridge host isolation'
	# Install the managed rules without deleting operator rules that share a port.
	ufw allow 443/tcp
	ufw insert 1 allow in on br-ln-smtp from 172.30.79.2 to 172.30.79.1 port 25 proto tcp comment 'LiteNAS system SMTP'
	ufw insert 1 allow in on br-ln-smtp from 172.30.79.3 to 172.30.79.1 port 25 proto tcp comment 'LiteNAS security SMTP'
	ufw insert 1 allow in on br-ln-mom-eg from 172.30.84.2 to 172.30.84.1 port 8084 proto tcp comment 'LiteNAS Moments geocoder'
	ufw deny 25/tcp
	ufw deny 465/tcp
	ufw deny 587/tcp
	ufw deny 80/tcp
	ufw --force enable
	ufw reload
	log.popTask
}

deploy.ufw.deploy() {
	deploy.ufw.installConfig
	deploy.ufw.applyPolicy
}
