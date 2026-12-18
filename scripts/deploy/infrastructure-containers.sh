#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

# Existing backup specs survive config deployment, so append new mounts on upgrades.
deploy.infrastructure.backupPath() {
	local spec="$1" section="$2" path="$3" kind="${4:-file}"
	if [ -f "$spec" ] && ! grep -Fxq "path=$path" "$spec"; then
		printf '\n[%s.%s]\npath=%s\noptional=true\n' "$kind" "$section" "$path" >>"$spec"
	fi
}

# Prepare a dedicated host identity and file log for a container service.
deploy.infrastructure.prepare() {
	local user="$1" log_file="$2" unit="$3" image="$4" profile="$5" archive="${6:-}"
	local uid gid path log_path legacy_path container
	for tool in docker getent groupadd id useradd install setfacl apparmor_parser; do
		log.requireCommand "$tool" "Install Docker, ACL, and AppArmor tooling."
	done
	if ! getent group lite-nas >/dev/null; then groupadd --system lite-nas; fi
	if ! getent group "$user" >/dev/null; then groupadd --system "$user"; fi
	if ! id "$user" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid "$user" "$user"
	fi
	uid="$(id -u "$user")" && gid="$(id -g "$user")" || return 1
	if [[ ! "$uid" =~ ^[0-9]+$ || ! "$gid" =~ ^[0-9]+$ ]]; then
		log.error "Invalid runtime identity for $user"
		return 1
	fi
	container="lite-nas-$unit"
	if [ "$unit" = nats-server ]; then container=lite-nas-nats; fi
	path=/var/log/lite-nas
	if [ -L "$path" ] || { [ -e "$path" ] && [ ! -d "$path" ]; }; then
		log.error "Expected the LiteNAS log directory: $path"
		return 1
	fi
	install -d -m 0751 -o root -g lite-nas "$path"
	log_path="$path/$log_file"
	legacy_path="/var/log/container-logs/$container/$log_file"
	if [ -L "$log_path" ] || { [ -e "$log_path" ] && [ ! -f "$log_path" ]; }; then
		log.error "Expected a regular LiteNAS log file: $log_path"
		return 1
	fi
	if [ ! -e "$log_path" ]; then
		if [ -f "$legacy_path" ]; then
			install -m 0640 -o "$user" -g "$user" "$legacy_path" "$log_path" || return 1
		else
			install -m 0640 -o "$user" -g "$user" /dev/null "$log_path" || return 1
		fi
	fi
	chown "$user:$user" "$log_path" && chmod 0640 "$log_path" || return 1
	if getent passwd syslog >/dev/null; then
		setfacl -m u:syslog:x "$path" && setfacl -m u:syslog:r "$log_path" || return 1
	fi
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		if [ -n "$archive" ]; then
			docker load "--input=$archive" || return 1
		else
			docker build --tag lite-nas/lite-nas-base:1.0.0 --file "$LITE_NAS_REPO_ROOT/docker/lite-nas-base/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/lite-nas-base" || return 1
			local build_name="$unit"
			if [ "$unit" = nats-server ]; then build_name=nats; fi
			docker build --tag "$image" --file "$LITE_NAS_REPO_ROOT/docker/${build_name}/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/${build_name}" || return 1
		fi
		deploy.refreshDockerAideRules || return 1
	fi
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/$profile" "/etc/apparmor.d/$profile" || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then apparmor_parser -r -I /etc/apparmor.d "/etc/apparmor.d/$profile" || return 1; fi
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/$unit.service" "/etc/systemd/system/$unit.service" || return 1
}

# Validate the configured NATS broker without mounting the certificate authority key.
deploy.infrastructure.validateNatsConfig() {
	local runtime_user="$1" authorization="${2:-/etc/nats-server/authorization.conf}"
	docker run --rm --network none --userns host --user "$runtime_user" \
		--volume /etc/nats-server.conf:/etc/nats-server.conf:ro \
		--volume /etc/nats-server/service.conf:/etc/nats-server/service.conf:ro \
		--volume /etc/nats-server/jetstream.conf:/etc/nats-server/jetstream.conf:ro \
		--mount "type=bind,src=$authorization,dst=/etc/nats-server/authorization.conf,readonly" \
		--mount type=bind,src=/etc/nats-server/accounts,dst=/etc/nats-server/accounts,readonly \
		--volume /etc/nats-server/tls.conf:/etc/nats-server/tls.conf:ro \
		--volume /etc/nats-server/logging.conf:/etc/nats-server/logging.conf:ro \
		--volume /etc/nats-server/certificates/server.crt:/etc/nats-server/certificates/server.crt:ro \
		--volume /etc/nats-server/certificates/server.key:/etc/nats-server/certificates/server.key:ro \
		--volume /etc/nats-server/certificates/root-ca.crt:/etc/nats-server/certificates/root-ca.crt:ro \
		--tmpfs /var/log:rw,nosuid,nodev,size=32m \
		"lite-nas/nats:$(packageVersion.serviceImageTag)" -c /etc/nats-server.conf -t
}

# Read from inside the container because docker cp can see the replacement
# host file while the running container still has the old inode bind-mounted.
deploy.infrastructure.refreshNatsAuthorization() {
	if systemctl is-active --quiet nats-server.service &&
		docker exec lite-nas-nats cat /etc/nats-server/authorization.conf |
		cmp -s -- /etc/nats-server/authorization.conf -; then
		return 0
	fi
	systemctl restart nats-server.service
}

# Retire the packaged standalone brokers before reusing their Docker aliases.
deploy.infrastructure.retireNatsPipes() {
	local template=/etc/systemd/system/lite-nas-nats@.service role
	[ -f "$template" ] || return 0
	for role in operational security ai; do
		systemctl disable --now "lite-nas-nats@$role.service" || return 1
	done
	rm -f -- "$template" || return 1
	systemctl daemon-reload
}

# Load NATS after TLS material exists, retaining its host account and service name.
deploy.infrastructure.nats() {
	local uid gid file manage_config="${2:-1}"
	deploy.containerizedGoService.installResourceSlice nats-server /etc/systemd/system || return 1
	deploy.infrastructure.prepare nats nats-server.log nats-server "lite-nas/nats:$(packageVersion.serviceImageTag)" usr.libexec.lite-nas.nats-container "${1:-}" || return 1
	uid="$(id -u nats)" && gid="$(id -g nats)" || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		for file in server.crt server.key root-ca.crt; do
			setfacl -m u:nats:r "/etc/nats-server/certificates/$file" || return 1
		done
		setfacl -m u:nats:rx /etc/nats-server/certificates || return 1
	fi
	install -d -m 0755 /etc/nats-server/accounts || return 1
	if [ "$LITE_NAS_REPO_ROOT" != /usr/libexec/lite-nas ]; then
		install -D -m 0755 "$LITE_NAS_REPO_ROOT/scripts/deploy/nats-networks.sh" \
			/usr/libexec/lite-nas/scripts/deploy/nats-networks.sh || return 1
		deploy.infrastructure.installNatsCLIRelay || return 1
	fi
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-cli-nats.service" \
		/etc/systemd/system/lite-nas-cli-nats.service || return 1
	deploy.containerizedGoService.installProfile lite-nas-cli-nats || return 1
	local listen_args=
	if [ "$manage_config" = 1 ]; then
		listen_args='-a 0.0.0.0'
	fi
	deploy.installGeneratedFile /etc/lite-nas/nats-server.env 0600 \
		printf 'NATS_UID=%s\nNATS_GID=%s\nNATS_IMAGE=%s\nNATS_LISTEN_ARGS=%s\n' \
		"$uid" "$gid" "lite-nas/nats:$(packageVersion.serviceImageTag)" "$listen_args" || return 1
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/nats-server.conf container-identity /etc/lite-nas/nats-server.env
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/systemd.conf nats-container /etc/systemd/system/nats-server.service
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/systemd.conf nats-server-slice /etc/systemd/system/system-lite_nas_nats_server.slice || return 1
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/apparmor.conf nats-container /etc/apparmor.d/usr.libexec.lite-nas.nats-container
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		deploy.infrastructure.validateNatsConfig "$uid:$gid" || return 1
		/usr/libexec/lite-nas/scripts/deploy/nats-networks.sh --prepare-only || return 1
	fi
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/nats-server.conf accounts /etc/nats-server/accounts directory || return 1
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/nats-server.conf role-certificates /etc/lite-nas/certificates/nats-roles directory || return 1
}

# Build the small static relay for source deployments. Packages ship it prebuilt.
deploy.infrastructure.installNatsCLIRelay() (
	set -e
	local build_dir
	build_dir="$(mktemp -d)"
	trap 'rm -rf -- "$build_dir"' EXIT
	cd "$LITE_NAS_REPO_ROOT/shared/go"
	CGO_ENABLED=0 go build -o "$build_dir/nats-cli-relay" ./cmd/nats-cli-relay
	deploy.installExecutable "$build_dir/nats-cli-relay" /usr/libexec/lite-nas/nats-cli-relay
)

# Install the HTTP networks and the host ingress relay used by Nginx.
deploy.infrastructure.webIngress() {
	if [ "$LITE_NAS_REPO_ROOT" != /usr/libexec/lite-nas ]; then
		deploy.installExecutable "$LITE_NAS_REPO_ROOT/configs/optional-containers/network.sh" \
			/usr/libexec/lite-nas/configs/optional-containers/network.sh || return 1
		deploy.installExecutable "$LITE_NAS_REPO_ROOT/scripts/deploy/http-networks.sh" \
			/usr/libexec/lite-nas/scripts/deploy/http-networks.sh || return 1
		deploy.infrastructure.installWebIngress || return 1
	fi
	if ! id lite-nas-web-ingress >/dev/null 2>&1; then
		useradd --system --user-group --no-create-home --shell /usr/sbin/nologin lite-nas-web-ingress || return 1
	fi
	local tunnel
	for tunnel in cloudflared tailscale; do
		if [ ! -e "/etc/lite-nas/docker-networks/$tunnel.args" ]; then
			install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/docker-networks/$tunnel.args" \
				"/etc/lite-nas/docker-networks/$tunnel.args" || return 1
		fi
	done
	local http_unit
	for http_unit in lite-nas-http-network.service lite-nas-http-ingress.service; do
		install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/$http_unit" \
			"/etc/systemd/system/$http_unit" || return 1
	done
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/docker-networks/http.nft" \
		/etc/lite-nas/docker-networks/http.nft || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] && deploy.hasUsableSystemd &&
		systemctl is-active --quiet lite-nas-http-network.service; then
		systemctl daemon-reload || return 1
		systemctl reload lite-nas-http-network.service || return 1
	fi
}

# Build the host HTTP relays for source deployments.
deploy.infrastructure.installWebIngress() (
	set -e
	local build_dir
	build_dir="$(mktemp -d)"
	trap 'rm -rf -- "$build_dir"' EXIT
	cd "$LITE_NAS_REPO_ROOT/shared/go"
	CGO_ENABLED=0 go build -o "$build_dir/" ./cmd/web-ingress ./cmd/moments-geocoder
	deploy.installExecutable "$build_dir/web-ingress" /usr/libexec/lite-nas/web-ingress
	deploy.installExecutable "$build_dir/moments-geocoder" /usr/libexec/lite-nas/moments-geocoder
)

# Load Postfix with the existing host queue and local mailbox ownership intact.
deploy.infrastructure.postfix() {
	local unit
	deploy.containerizedGoService.installResourceSlice postfix /etc/systemd/system || return 1
	deploy.infrastructure.prepare postfix postfix.log postfix "lite-nas/postfix:$(packageVersion.serviceImageTag)" usr.libexec.lite-nas.postfix-container "${1:-}" || return 1
	if [ "$LITE_NAS_REPO_ROOT" != /usr/libexec/lite-nas ]; then
		install -D -m 0755 "$LITE_NAS_REPO_ROOT/scripts/deploy/smtp-network.sh" \
			/usr/libexec/lite-nas/scripts/deploy/smtp-network.sh || return 1
	fi
	for unit in lite-nas-smtp.socket lite-nas-smtp.service; do
		install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/$unit" "/etc/systemd/system/$unit" || return 1
	done
	if ! getent group postdrop >/dev/null; then groupadd --system postdrop; fi
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] && [ -f /etc/apparmor.d/usr.lib.postfix.sbin ]; then
		if ! apparmor_parser -R -I /etc/apparmor.d /etc/apparmor.d/usr.lib.postfix.sbin; then
			log.warn "The old Postfix profile was not loaded; removing its stale file."
		fi
		rm /etc/apparmor.d/usr.lib.postfix.sbin || return 1
	fi
	for directory in /var/spool/postfix /var/lib/postfix /var/mail /etc/postfix; do
		if [ -L "$directory" ] || { [ -e "$directory" ] && [ ! -d "$directory" ]; }; then
			log.error "Expected a Postfix state directory: $directory"
			return 1
		fi
		if [ ! -d "$directory" ]; then install -d -m 0755 "$directory"; fi
	done
	for file in /etc/aliases /etc/aliases.db; do
		if [ -L "$file" ] || { [ -e "$file" ] && [ ! -f "$file" ]; }; then
			log.error "Expected a regular Postfix alias file: $file"
			return 1
		fi
		if [ ! -e "$file" ]; then install -m 0644 /dev/null "$file"; fi
	done
	deploy.installGeneratedFile /etc/lite-nas/postfix.env 0600 \
		printf 'POSTFIX_IMAGE=%s\n' "lite-nas/postfix:$(packageVersion.serviceImageTag)" || return 1
	if [ -f /etc/lite-nas/backup.d/apparmor.conf ]; then
		sed -i 's|^path=/etc/apparmor.d/usr.lib.postfix.sbin$|path=/etc/apparmor.d/usr.libexec.lite-nas.postfix-container|' /etc/lite-nas/backup.d/apparmor.conf
	fi
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/postfix.conf container-identity /etc/lite-nas/postfix.env
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/postfix.conf config /etc/postfix directory
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/postfix.conf queue /var/spool/postfix directory
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/postfix.conf data /var/lib/postfix directory
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/postfix.conf mail /var/mail directory
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/postfix.conf aliases /etc/aliases
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/postfix.conf aliases-db /etc/aliases.db
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/systemd.conf postfix-container /etc/systemd/system/postfix.service
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/apparmor.conf postfix-container /etc/apparmor.d/usr.libexec.lite-nas.postfix-container
}
