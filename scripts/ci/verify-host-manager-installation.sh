#!/usr/bin/env bash
set -euo pipefail

# Run after package installation to verify the privileged workers are actually
# executing under the profiles and Unix accounts shipped by the package.
for manager in session-manager journal-manager; do
	user="lite-nas-$manager"
	unit="$user.service"
	profile="/usr/libexec/lite-nas/$manager"
	main_pid="$(systemctl show --property=MainPID --value "$unit")"
	if [[ ! "$main_pid" =~ ^[1-9][0-9]*$ ]]; then
		echo "Invalid MainPID for $unit: $main_pid" >&2
		exit 1
	fi
	if [ "$(systemctl show --property=User --value "$unit")" != "$user" ]; then
		echo "Wrong service user for $unit" >&2
		exit 1
	fi
	if [ "$(cat "/proc/$main_pid/attr/current")" != "$profile (enforce)" ]; then
		echo "AppArmor is not enforcing $profile" >&2
		exit 1
	fi
	visudo -c -f "/etc/sudoers.d/$user" >/dev/null
done

for service in system-service-monitor service-watchdog services-manager; do
	unit="lite-nas-$service.service"
	container="lite-nas-$service"
	profile="lite-nas-$service-container"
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
done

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
