#!/usr/bin/env bash
set -euo pipefail

# Verify installed workloads are running with their container AppArmor profiles.
for service in system-service-monitor service-watchdog services-manager session-manager service-metrics mount-monitor journal-manager; do
	unit="lite-nas-$service.service"
	container="lite-nas-$service"
	profile="lite-nas-$service-container"
	if [ "$service" = journal-manager ]; then
		profile="$container"
	fi
	if ! systemctl is-active --quiet "$unit"; then
		echo "$service container unit is not active" >&2
		exit 1
	fi
	if [ "$(docker inspect --format='{{.State.Running}}' "$container")" != true ]; then
		echo "$service container is not running" >&2
		exit 1
	fi
	if [ "$(docker inspect --format='{{.AppArmorProfile}}' "$container")" != "$profile" ]; then
		echo "$service container AppArmor profile is not enforcing" >&2
		exit 1
	fi
	if [[ "$service" == session-manager || "$service" == service-metrics || "$service" == mount-monitor ]]; then
		expected_user="$(id -u "$container"):$(id -g "$container")"
		if [ "$(docker inspect --format='{{.Config.User}}' "$container")" != "$expected_user" ]; then
			echo "$service container is using the wrong Unix identity" >&2
			exit 1
		fi
	fi
done

mount_group="$(getent group lite-nas | cut -d: -f3)"
if [ "$(docker inspect --format='{{join .HostConfig.GroupAdd " "}}' lite-nas-mount-monitor)" != "$mount_group" ]; then
	echo "Mount Monitor has the wrong supplementary group list" >&2
	exit 1
fi

mount_source="$(docker inspect --format='{{range .Mounts}}{{if eq .Destination "/mnt/host/mountinfo"}}{{.Source}}:{{.RW}}{{end}}{{end}}' lite-nas-mount-monitor)"
if [ "$mount_source" != /proc/1/mountinfo:false ]; then
	echo "Mount Monitor is missing its read-only host mount table" >&2
	exit 1
fi

# Exercise loginctl through the container profile as the configured runtime user.
docker exec lite-nas-session-manager /usr/bin/loginctl list-sessions --no-legend --no-pager >/dev/null

usb_unit=lite-nas-usb-manager.service
if ! systemctl is-active --quiet "$usb_unit"; then
	echo "USB Manager container unit is not active" >&2
	exit 1
fi
if [ "$(docker inspect --format='{{.State.Running}}' lite-nas-usb-manager)" != true ]; then
	echo "USB Manager container is not running" >&2
	exit 1
fi
if [ "$(docker inspect --format='{{.AppArmorProfile}}' lite-nas-usb-manager)" != lite-nas-usb-manager-container ]; then
	echo "USB Manager container AppArmor profile is not enforcing" >&2
	exit 1
fi
