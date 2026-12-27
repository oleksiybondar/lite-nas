#!/usr/bin/env bash

if [ -n "${LITE_NAS_NGINX_DEPLOY_LOADED:-}" ]; then
	return 0
fi
readonly LITE_NAS_NGINX_DEPLOY_LOADED=1

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"

readonly LITE_NAS_NGINX_SERVICE_NAME="${LITE_NAS_NGINX_SERVICE_NAME:-lite-nas-nginx}"
readonly LITE_NAS_NGINX_CONFIG_ROOT="${LITE_NAS_NGINX_CONFIG_ROOT:-/etc/nginx}"
readonly LITE_NAS_NGINX_SITE_NAME="${LITE_NAS_NGINX_SITE_NAME:-lite-nas-web-gateway.conf}"
readonly LITE_NAS_NGINX_SITE_SOURCE="${LITE_NAS_NGINX_SITE_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/nginx/sites-available/$LITE_NAS_NGINX_SITE_NAME}"
readonly LITE_NAS_NGINX_FILE_SERVICE_SNIPPET_SOURCE="${LITE_NAS_NGINX_FILE_SERVICE_SNIPPET_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/nginx/snippets/lite-nas-file-service.conf}"
readonly LITE_NAS_NGINX_FILE_SERVICE_SNIPPET_TARGET="${LITE_NAS_NGINX_FILE_SERVICE_SNIPPET_TARGET:-$LITE_NAS_NGINX_CONFIG_ROOT/snippets/lite-nas-file-service.conf}"
readonly LITE_NAS_NGINX_STREAM_SERVICE_SNIPPET_SOURCE="${LITE_NAS_NGINX_STREAM_SERVICE_SNIPPET_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/nginx/snippets/lite-nas-stream-service.conf}"
readonly LITE_NAS_NGINX_STREAM_SERVICE_SNIPPET_TARGET="${LITE_NAS_NGINX_STREAM_SERVICE_SNIPPET_TARGET:-$LITE_NAS_NGINX_CONFIG_ROOT/snippets/lite-nas-stream-service.conf}"
readonly LITE_NAS_NGINX_MOMENTS_SNIPPET_SOURCE="${LITE_NAS_NGINX_MOMENTS_SNIPPET_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/nginx/snippets/lite-nas-moments-embedded.conf}"
readonly LITE_NAS_NGINX_MOMENTS_SNIPPET_TARGET="${LITE_NAS_NGINX_MOMENTS_SNIPPET_TARGET:-$LITE_NAS_NGINX_CONFIG_ROOT/snippets/lite-nas-moments-embedded.conf}"
readonly LITE_NAS_NGINX_MOMENTS_SITE_SOURCE="${LITE_NAS_NGINX_MOMENTS_SITE_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/nginx/sites-available/lite-nas-moments.conf}"
readonly LITE_NAS_NGINX_MOMENTS_SITE_TARGET="${LITE_NAS_NGINX_MOMENTS_SITE_TARGET:-$LITE_NAS_NGINX_CONFIG_ROOT/sites-available/lite-nas-moments.conf}"
readonly LITE_NAS_NGINX_SITES_AVAILABLE_DIR="${LITE_NAS_NGINX_SITES_AVAILABLE_DIR:-$LITE_NAS_NGINX_CONFIG_ROOT/sites-available}"
readonly LITE_NAS_NGINX_SITES_ENABLED_DIR="${LITE_NAS_NGINX_SITES_ENABLED_DIR:-$LITE_NAS_NGINX_CONFIG_ROOT/sites-enabled}"
readonly LITE_NAS_NGINX_SITE_TARGET="${LITE_NAS_NGINX_SITE_TARGET:-$LITE_NAS_NGINX_SITES_AVAILABLE_DIR/$LITE_NAS_NGINX_SITE_NAME}"
readonly LITE_NAS_NGINX_SITE_SYMLINK="${LITE_NAS_NGINX_SITE_SYMLINK:-$LITE_NAS_NGINX_SITES_ENABLED_DIR/$LITE_NAS_NGINX_SITE_NAME}"
readonly LITE_NAS_NGINX_DEFAULT_SITE_SYMLINK="${LITE_NAS_NGINX_DEFAULT_SITE_SYMLINK:-$LITE_NAS_NGINX_SITES_ENABLED_DIR/default}"
readonly LITE_NAS_NGINX_CERTIFICATE_DIR="${LITE_NAS_NGINX_CERTIFICATE_DIR:-/etc/lite-nas/certificates/nginx}"
readonly LITE_NAS_NGINX_CERTIFICATE_FILE="${LITE_NAS_NGINX_CERTIFICATE_FILE:-$LITE_NAS_NGINX_CERTIFICATE_DIR/server.crt}"
readonly LITE_NAS_NGINX_CERTIFICATE_KEY_FILE="${LITE_NAS_NGINX_CERTIFICATE_KEY_FILE:-$LITE_NAS_NGINX_CERTIFICATE_DIR/server.key}"
readonly LITE_NAS_NGINX_MOMENTS_CERTIFICATE_FILE="${LITE_NAS_NGINX_MOMENTS_CERTIFICATE_FILE:-$LITE_NAS_NGINX_CERTIFICATE_DIR/moments.crt}"
readonly LITE_NAS_NGINX_MOMENTS_CERTIFICATE_KEY_FILE="${LITE_NAS_NGINX_MOMENTS_CERTIFICATE_KEY_FILE:-$LITE_NAS_NGINX_CERTIFICATE_DIR/moments.key}"

deploy.nginx.requireTools() {
	local tool
	local tools=(
		install
		ln
		readlink
		rm
	)

	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required nginx tooling and retry."
	done
}

deploy.nginx.installSiteConfig() {
	local old_moments_link=/usr/share/lite-nas/nginx/moments.conf

	if [ ! -f "$LITE_NAS_NGINX_SITE_SOURCE" ]; then
		log.error "Missing LiteNAS nginx site config source: $LITE_NAS_NGINX_SITE_SOURCE"
		exit 1
	fi
	if [ ! -f "$LITE_NAS_NGINX_FILE_SERVICE_SNIPPET_SOURCE" ]; then
		log.error "Missing LiteNAS file-service nginx snippet: $LITE_NAS_NGINX_FILE_SERVICE_SNIPPET_SOURCE"
		exit 1
	fi
	if [ ! -f "$LITE_NAS_NGINX_STREAM_SERVICE_SNIPPET_SOURCE" ]; then
		log.error "Missing LiteNAS stream-service nginx snippet: $LITE_NAS_NGINX_STREAM_SERVICE_SNIPPET_SOURCE"
		exit 1
	fi
	if [ ! -f "$LITE_NAS_NGINX_MOMENTS_SITE_SOURCE" ] || [ ! -f "$LITE_NAS_NGINX_MOMENTS_SNIPPET_SOURCE" ]; then
		log.error "Missing Moments nginx site or embedded mount source."
		exit 1
	fi
	if [ -L "$old_moments_link" ] && [ "$(readlink "$old_moments_link")" = "/usr/share/lite-nas/moments/nginx/moments.conf" ]; then
		rm -f "$old_moments_link"
	fi

	install -d -m 0755 "$LITE_NAS_NGINX_SITES_AVAILABLE_DIR" "$LITE_NAS_NGINX_SITES_ENABLED_DIR"
	install -m 0644 "$LITE_NAS_NGINX_SITE_SOURCE" "$LITE_NAS_NGINX_SITE_TARGET"
	install -m 0644 "$LITE_NAS_NGINX_MOMENTS_SITE_SOURCE" "$LITE_NAS_NGINX_MOMENTS_SITE_TARGET"
	install -D -m 0644 "$LITE_NAS_NGINX_FILE_SERVICE_SNIPPET_SOURCE" "$LITE_NAS_NGINX_FILE_SERVICE_SNIPPET_TARGET"
	install -D -m 0644 "$LITE_NAS_NGINX_STREAM_SERVICE_SNIPPET_SOURCE" "$LITE_NAS_NGINX_STREAM_SERVICE_SNIPPET_TARGET"
	install -D -m 0644 "$LITE_NAS_NGINX_MOMENTS_SNIPPET_SOURCE" "$LITE_NAS_NGINX_MOMENTS_SNIPPET_TARGET"
}

deploy.nginx.ensureCertificateAssets() {
	local required_file
	local required_files=(
		"$LITE_NAS_NGINX_CERTIFICATE_FILE"
		"$LITE_NAS_NGINX_CERTIFICATE_KEY_FILE"
		"$LITE_NAS_NGINX_MOMENTS_CERTIFICATE_FILE"
		"$LITE_NAS_NGINX_MOMENTS_CERTIFICATE_KEY_FILE"
	)

	for required_file in "${required_files[@]}"; do
		if [ -f "$required_file" ]; then
			continue
		fi

		log.error "Missing nginx certificate asset: $required_file"
		log.error "Run scripts/rotate-nginx-certificates.sh before deploying nginx."
		exit 1
	done
}

deploy.nginx.grantCertificateACLs() {
	local user=lite-nas-nginx
	local directory
	local certificate_file
	local certificate_files=(
		"$LITE_NAS_NGINX_CERTIFICATE_FILE"
		"$LITE_NAS_NGINX_CERTIFICATE_KEY_FILE"
		"$LITE_NAS_NGINX_MOMENTS_CERTIFICATE_FILE"
		"$LITE_NAS_NGINX_MOMENTS_CERTIFICATE_KEY_FILE"
	)

	log.requireCommand setfacl "Install ACL tooling before deploying nginx."
	if ! id "$user" >/dev/null 2>&1; then
		log.error "Missing Nginx runtime user: $user"
		return 1
	fi

	for directory in /etc/lite-nas /etc/lite-nas/certificates; do
		setfacl -m "u:$user:--x" "$directory" || return 1
	done
	setfacl -m "u:$user:rx" "$LITE_NAS_NGINX_CERTIFICATE_DIR" || return 1
	for certificate_file in "${certificate_files[@]}"; do
		setfacl -m "u:$user:r" "$certificate_file" || return 1
	done
}

deploy.nginx.enableSite() {
	ln -sfn "$LITE_NAS_NGINX_SITE_TARGET" "$LITE_NAS_NGINX_SITE_SYMLINK"

	if [ -L "$LITE_NAS_NGINX_DEFAULT_SITE_SYMLINK" ]; then
		rm -f "$LITE_NAS_NGINX_DEFAULT_SITE_SYMLINK"
	fi
}

deploy.nginx.validateConfig() {
	log.requireCommand "docker" "Install Docker and retry."
	deploy.nginx.ensureCertificateAssets
	deploy.nginx.grantCertificateACLs || return 1
	log.pushTask "Validating nginx configuration"
	docker run --rm --network none --sysctl=net.ipv4.ip_nonlocal_bind=1 --userns host --read-only \
		--cap-drop=ALL --cap-add=NET_BIND_SERVICE --cap-add=SETUID --cap-add=SETGID \
		--security-opt=no-new-privileges --user=0:0 --entrypoint=/usr/bin/setpriv \
		--tmpfs /tmp:rw,nosuid,nodev,size=64m \
		--volume /etc/nginx:/etc/nginx:ro \
		--volume /etc/lite-nas/certificates/nginx:/etc/lite-nas/certificates/nginx:ro \
		--volume /usr/share/lite-nas:/usr/share/lite-nas:ro \
		--volume /var/log/lite-nas/nginx-access.log:/var/log/lite-nas/nginx-access.log:rw \
		--volume /var/log/lite-nas/nginx-error.log:/var/log/lite-nas/nginx-error.log:rw \
		"lite-nas/nginx:$(packageVersion.serviceImageTag)" \
		--ambient-caps=+net_bind_service --inh-caps=+net_bind_service \
		--reuid="$(id -u lite-nas-nginx)" --regid="$(id -g lite-nas-nginx)" \
		--clear-groups -- /usr/sbin/nginx -t
	log.popTask
}

deploy.nginx.enableAndStart() {
	if deploy.hasUsableSystemd; then
		systemctl disable --now nginx.service 2>/dev/null || true
		systemctl daemon-reload
		systemctl enable "$LITE_NAS_NGINX_SERVICE_NAME.service"

		if systemctl is-active --quiet "$LITE_NAS_NGINX_SERVICE_NAME.service"; then
			if [ "$(docker inspect --format '{{if and (index .NetworkSettings.Networks "cloudflared-docker") (index .NetworkSettings.Networks "tailscale-docker")}}direct{{end}}' lite-nas-nginx)" != direct ]; then
				systemctl restart "$LITE_NAS_NGINX_SERVICE_NAME.service"
			else
				systemctl reload "$LITE_NAS_NGINX_SERVICE_NAME.service"
			fi
			return 0
		fi

		systemctl start "$LITE_NAS_NGINX_SERVICE_NAME.service"
		return 0
	fi

	log.warn "No usable service manager is available for ${LITE_NAS_NGINX_SERVICE_NAME}.service; skipping enable/start."
}

deploy.nginx.deploy() {
	local should_start="${1:-1}"

	deploy.nginx.installSiteConfig
	deploy.nginx.enableSite

	if [ "$should_start" = "1" ]; then
		deploy.nginx.ensureCertificateAssets
		deploy.nginx.validateConfig
		deploy.nginx.enableAndStart
		return 0
	fi

	log.info "Skipping nginx enable/start."
}
