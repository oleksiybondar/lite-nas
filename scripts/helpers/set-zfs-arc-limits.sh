#!/bin/sh
set -eu

arc_max_path=/sys/module/zfs/parameters/zfs_arc_max
arc_min_path=/sys/module/zfs/parameters/zfs_arc_min

for limit in "${ARC_MIN:-}" "${ARC_MAX:-}"; do
	case "$limit" in
	'' | *[!0-9]*)
		echo "ARC_MIN and ARC_MAX must be integer byte counts" >&2
		exit 1
		;;
	esac
done

if ! [ "$ARC_MIN" -gt 0 ] || ! [ "$ARC_MIN" -le "$ARC_MAX" ]; then
	echo "ARC limits must satisfy 0 < ARC_MIN <= ARC_MAX" >&2
	exit 1
fi

if [ ! -e "$arc_max_path" ] || [ ! -e "$arc_min_path" ]; then
	echo "ZFS ARC parameters are unavailable; skipping"
	exit 0
fi

# Lower the minimum first if it would otherwise exceed the new maximum.
read -r current_min <"$arc_min_path"
if [ "$current_min" -gt "$ARC_MAX" ]; then
	printf '%s\n' "$ARC_MIN" >"$arc_min_path"
	printf '%s\n' "$ARC_MAX" >"$arc_max_path"
else
	printf '%s\n' "$ARC_MAX" >"$arc_max_path"
	printf '%s\n' "$ARC_MIN" >"$arc_min_path"
fi

echo "Applied ZFS ARC limits: min=$ARC_MIN max=$ARC_MAX"
