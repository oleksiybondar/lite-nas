#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/nginx.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/nginx-container.sh"

sudo.guard.requireRoot "scripts/install-nginx-container.sh"
log.requireCommand apt-get "Install on a Debian or Ubuntu host with apt-get."
"$SCRIPT_DIR/install-runtime-dependencies.sh"
"$SCRIPT_DIR/rotate-nginx-certificates.sh" --if-missing
install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/nginx/nginx.conf" /etc/nginx/nginx.conf
install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/nginx/mime.types" /etc/nginx/mime.types
deploy.nginx.installSiteConfig
deploy.nginx.enableSite

deploy.nginxContainer.deploy 0
deploy.nginx.validateConfig

# Keep /etc/nginx conffiles while removing the local server and its port listener.
systemctl disable --now nginx.service 2>/dev/null || true
installed_nginx_packages=()
for package in nginx nginx-common nginx-core nginx-full nginx-light nginx-extras; do
	if dpkg-query -W -f='${db:Status-Abbrev}' "$package" 2>/dev/null | grep -q '^ii'; then
		installed_nginx_packages+=("$package")
	fi
done
if [ "${#installed_nginx_packages[@]}" -gt 0 ]; then
	apt-get remove -y "${installed_nginx_packages[@]}"
fi

systemctl daemon-reload
deploy.enableAndRefreshService lite-nas-nginx.service
