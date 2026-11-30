#!/usr/bin/env bash

if [ -n "${LITE_NAS_RESTART_AFFECTED_LOADED:-}" ]; then
	return 0
fi
readonly LITE_NAS_RESTART_AFFECTED_LOADED=1

affected_services=(
	apparmor
	nats-server
	postfix
)
systemd_reloaded=0

deploy.reloadSystemdOnce() {
	if [ "$systemd_reloaded" -eq 1 ]; then
		return
	fi

	if ! deploy.hasUsableSystemd; then
		log.warn "Systemd is not available in this environment; skipping dependency service reload."
		systemd_reloaded=1
		return
	fi

	log.pushTask "Reloading systemd manager configuration"
	log.popTask
	systemd_reloaded=1
}

deploy.restartService() {
	local service="$1"

	if deploy.hasUsableSystemd; then
		deploy.reloadSystemdOnce
		systemctl restart "$service"
		return
	fi

	if deploy.hasServiceCommand; then
		if service "$service" restart >/dev/null 2>&1; then
			return
		fi

		log.warn "Service command is present but cannot restart $service in this environment; skipping."
		return
	fi

	log.warn "No usable service manager is available for $service; skipping restart."
}

deploy.enableService() {
	local service="$1"

	if deploy.hasUsableSystemd; then
		deploy.reloadSystemdOnce
		systemctl enable "$service"
		return
	fi

	if deploy.hasServiceCommand; then
		return
	fi

	log.warn "No usable service manager is available for $service; skipping enable."
}

deploy.restartAffectedServices() {
	local service

	log.pushTask "Enabling and restarting affected services"
	for service in "${affected_services[@]}"; do
		deploy.enableService "$service"
		deploy.restartService "$service"
	done
	deploy.configureLogRetention
	log.popTask
}

# Apply host log retention and start the two daily maintenance timers.
deploy.configureLogRetention() {
	if [ "${LITE_NAS_LOG_RETENTION_CONFIGURED:-0}" = 1 ]; then
		return 0
	fi
	if ! deploy.hasUsableSystemd; then
		log.warn "Systemd is unavailable; skipping host log retention timers."
		return 0
	fi
	systemctl daemon-reload
	systemctl restart systemd-journald.service
	systemctl enable --now logrotate.timer
	systemctl enable --now lite-nas-journal-vacuum.timer
	journalctl --rotate --vacuum-size=50M
	LITE_NAS_LOG_RETENTION_CONFIGURED=1
}
