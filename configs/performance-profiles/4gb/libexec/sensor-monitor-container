#!/usr/bin/env bash
set -euo pipefail

for variable in SENSOR_MONITOR_UID SENSOR_MONITOR_GID SENSOR_MONITOR_LITE_NAS_GID; do
	if [[ ! "${!variable:-}" =~ ^[0-9]+$ ]]; then
		printf 'Invalid or missing numeric value for %s\n' "$variable" >&2
		exit 1
	fi
done
if [[ ! "${SENSOR_MONITOR_IMAGE:-}" =~ ^[A-Za-z0-9][A-Za-z0-9._:/-]*$ ]]; then
	printf 'Invalid or missing SENSOR_MONITOR_IMAGE\n' >&2
	exit 1
fi

device_options=()
if [[ -c /dev/vcio || -c /dev/vcio_gencmd ]]; then
	video_gid="${SENSOR_MONITOR_VIDEO_GID:-}"
	if [[ ! "$video_gid" =~ ^[0-9]+$ ]]; then
		printf 'Raspberry Pi device is present but SENSOR_MONITOR_VIDEO_GID is invalid\n' >&2
		exit 1
	fi
	device_options+=(--group-add="$video_gid")
	if [[ -c /dev/vcio ]]; then
		device_options+=(--device=/dev/vcio:/dev/vcio:rw)
	fi
	if [[ -c /dev/vcio_gencmd ]]; then
		device_options+=(--device=/dev/vcio_gencmd:/dev/vcio_gencmd:rw)
	fi
fi

exec /usr/bin/docker run \
	--rm \
	--name lite-nas-sensor-monitor \
	--cgroup-parent=system-lite_nas_sensor_monitor.slice \
	--memory=16m \
	--memory-swap=33m \
	--label org.lite-nas.origin=lite-nas \
	--log-driver=none \
	--network lite-nas-monitoring \
	--userns host \
	--read-only \
	--cap-drop=ALL \
	--pids-limit=64 \
	--security-opt=no-new-privileges \
	--security-opt=apparmor=lite-nas-sensor-monitor \
	--user="${SENSOR_MONITOR_UID}:${SENSOR_MONITOR_GID}" \
	--group-add="${SENSOR_MONITOR_LITE_NAS_GID}" \
	"${device_options[@]}" \
	--mount type=bind,src=/etc/lite-nas/sensor-monitor.conf,dst=/etc/lite-nas/sensor-monitor.conf,readonly \
	--mount type=bind,src=/etc/lite-nas/sensor-names.json,dst=/etc/lite-nas/sensor-names.json,readonly \
	--mount type=bind,src=/etc/lite-nas/certificates/transport/root-ca.crt,dst=/etc/lite-nas/certificates/transport/root-ca.crt,readonly \
	--mount type=bind,src=/etc/lite-nas/certificates/transport/lite-nas-sensor-monitor,dst=/etc/lite-nas/certificates/transport/lite-nas-sensor-monitor,readonly \
	--mount type=bind,src=/,dst=/mnt/host,readonly,bind-propagation=rslave \
	--mount type=bind,src=/var/log/lite-nas/sensor-monitor.log,dst=/var/log/sensor-monitor.log \
	"${SENSOR_MONITOR_IMAGE}"
