#!/usr/bin/env bash

# Install the two manager containers and their dedicated host command executors.
deploy.networkManagement.installServices() {
	local binary="$1"
	local archives_dir="${2:-}"
	local repo="$LITE_NAS_REPO_ROOT"
	local service user image prefix unit archive

	deploy.containerizedGoService.requireTools || return 1
	if [[ ! -x /usr/sbin/ufw || ! -x /usr/sbin/ip ]]; then
		log.error "Network management requires host iproute2 and UFW."
		return 1
	fi
	deploy.installExecutable "$binary" /usr/libexec/lite-nas/network-managers || return 1
	for service in network-manager firewall-manager; do
		archive=""
		if [[ -n "$archives_dir" ]]; then
			archive="$archives_dir/$service-image.tar"
		fi
		user="lite-nas-$service"
		image="lite-nas/$service:$(packageVersion.serviceImageTag)"
		prefix="${service^^}"
		prefix="${prefix//-/_}"
		if ! getent group "$user" >/dev/null; then groupadd --system "$user" || return 1; fi
		if ! id "$user" >/dev/null 2>&1; then
			useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid "$user" "$user" || return 1
		fi
		if [[ "$(id -gn "$user")" != "$user" ]]; then
			log.error "Expected a dedicated primary group for $user."
			return 1
		fi
		if [[ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]]; then
			"$repo/scripts/rotate-nats-certificates.sh" --if-missing --no-restart --user "$user" || return 1
		fi
		deploy.installMergedConfig "$repo/configs/etc/lite-nas/$service.conf" "/etc/lite-nas/$service.conf" "$user" lite-nas || return 1
		deploy.containerizedGoService.setConfigValue "/etc/lite-nas/$service.conf" messaging url \
			tls://lite-nas-nats-operational:4222 tls://127.0.0.1:4222 || return 1
		deploy.containerizedGoService.prepareLogTarget "$user" "$user" /var/log/lite-nas "/var/log/lite-nas/$service.log" || return 1
		deploy.containerizedGoService.installImage "$binary" "$image" "$repo/docker/$service/Dockerfile" network-managers "$archive" || return 1
		deploy.containerizedGoService.installEnvironment "$user" "$user" "/etc/lite-nas/$service.env" "$prefix" "$image" lite-nas || return 1
		deploy.containerizedGoService.installProfile "usr.libexec.lite-nas.$service-container" || return 1
		deploy.containerizedGoService.installProfile "$user-command" || return 1
		deploy.containerizedGoService.installLogAnalysisDropIn "$repo/configs/etc/lite-nas/log-analysis/rules.d/$service-audit.json" || return 1
		install -D -m 0644 "$repo/configs/etc/lite-nas/backup.d/$service.conf" "/etc/lite-nas/backup.d/$service.conf" || return 1
		deploy.containerizedGoService.installResourceSlice "$service" /etc/systemd/system || return 1
		for unit in "$user.service" "$user-command.socket" "$user-command@.service"; do
			install -D -m 0644 "$repo/configs/etc/systemd/system/$unit" "/etc/systemd/system/$unit" || return 1
		done
	done
}

# Publish the standalone bundle before Nginx starts or reloads.
deploy.networkManagement.installUI() {
	local source="$1" target=/usr/share/lite-nas/network-management
	if [[ ! -f "$source/index.html" || ! -d "$source/assets" ]]; then
		log.error "Missing Networking Vite assets in $source."
		return 1
	fi
	install -d -m 0755 "$target" /usr/share/lite-nas/nginx || return 1
	cp -R "$source/." "$target/" || return 1
	find "$target" -type d -exec chmod 0755 {} + || return 1
	find "$target" -type f -exec chmod 0644 {} + || return 1
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/apps/network-management/nginx/network-management.conf" "$target/nginx/network-management.conf" || return 1
	ln -sfn "$target/nginx/network-management.conf" /usr/share/lite-nas/nginx/network-management.conf
}

# Start the managers after the shared services are ready.
deploy.networkManagement.startServices() {
	deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
	deploy.enableAndRefreshService lite-nas-network-manager.service || return 1
	deploy.enableAndRefreshService lite-nas-firewall-manager.service
}
