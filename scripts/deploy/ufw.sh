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
		awk
		grep
		install
		sed
		sort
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

deploy.ufw.deleteNumberedRule() {
	local rule_number="$1"

	ufw --force delete "$rule_number" >/dev/null
}

deploy.ufw.removeAllowRulesForPort() {
	local port="$1"
	local status_output
	local rule_numbers
	local rule_number

	status_output="$(LC_ALL=C ufw status numbered || true)"
	rule_numbers="$(printf '%s\n' "$status_output" |
		awk -v port="$port" '
			port == 80 && /172\.30\.78\.1[[:space:]]+80(,8081)?\/tcp on br-cloudflared[[:space:]]+ALLOW IN[[:space:]]+172\.30\.78\.2[[:space:]]+# LiteNAS cloudflared$/ {
				next
			}
			$0 ~ (port "/tcp") && /ALLOW IN/ {
			if (match($0, /^\[[[:space:]]*[0-9]+]/)) {
				rule = substr($0, RSTART + 1, RLENGTH - 2)
				gsub(/[[:space:]]/, "", rule)
				print rule
			}
		}' |
		sort -rn)"

	if [ -z "$rule_numbers" ]; then
		return 0
	fi

	log.pushTask "Removing UFW allow rules for ${port}/tcp"
	while IFS= read -r rule_number; do
		if [ -z "$rule_number" ]; then
			continue
		fi
		deploy.ufw.deleteNumberedRule "$rule_number"
	done <<<"$rule_numbers"
	log.popTask
}

deploy.ufw.applyPolicy() {
	log.requireCommand "ufw" "Install UFW and retry."
	log.pushTask "Applying LiteNAS UFW policy"
	# Keep the allow list extensible through explicit rules before the default policy.
	ufw default deny incoming
	ufw default deny routed
	ufw default allow outgoing
	# Preserve Docker's default bridge for internal pipelines.
	ufw --force delete allow in on docker0
	ufw insert 1 deny in on docker0 comment 'LiteNAS default bridge host isolation'
	deploy.ufw.removeAllowRulesForPort 80
	deploy.ufw.removeAllowRulesForPort 25
	deploy.ufw.removeAllowRulesForPort 465
	deploy.ufw.removeAllowRulesForPort 587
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
