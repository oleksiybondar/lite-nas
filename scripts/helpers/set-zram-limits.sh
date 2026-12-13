#!/bin/sh
set -eu

config=/run/systemd/zram-generator.conf.d/90-litenas.conf
swap_unit=dev-zram0.swap
ZRAM_RESIDENT_LIMIT_MIB=${ZRAM_RESIDENT_LIMIT_MIB-2048}

case "${ZRAM_SIZE_MIB:-}" in
'' | *[!0-9]*)
	echo "ZRAM_SIZE_MIB must be a positive integer" >&2
	exit 1
	;;
esac
if ! [ "$ZRAM_SIZE_MIB" -gt 0 ]; then
	echo "ZRAM_SIZE_MIB must be a positive integer" >&2
	exit 1
fi

case "$ZRAM_RESIDENT_LIMIT_MIB" in
'' | *[!0-9]*)
	echo "ZRAM_RESIDENT_LIMIT_MIB must be a positive integer" >&2
	exit 1
	;;
esac
if ! [ "$ZRAM_RESIDENT_LIMIT_MIB" -gt 0 ]; then
	echo "ZRAM_RESIDENT_LIMIT_MIB must be a positive integer" >&2
	exit 1
fi

apply_vm_settings() {
	printf '%s\n' 100 >/proc/sys/vm/swappiness
	printf '%s\n' 0 >/proc/sys/vm/page-cluster
}

# Never reset a configured device or take over another zram setup.
for size_file in /sys/block/zram*/disksize; do
	[ -r "$size_file" ] || continue
	read -r device_size <"$size_file"
	[ "$device_size" = 0 ] && continue
	if [ "$size_file" = /sys/block/zram0/disksize ] && [ -f "$config" ] &&
		systemctl is-active --quiet "$swap_unit"; then
		apply_vm_settings
		echo "LiteNAS zram swap is active; configuration changes take effect after reboot"
	else
		echo "A configured zram device already exists; leaving it in place"
	fi
	exit 0
done

install -d -m 0755 "${config%/*}"
temporary_config=$(mktemp "${config}.XXXXXX")
trap 'rm -f -- "$temporary_config"' EXIT
cat >"$temporary_config" <<EOF
[zram0]
zram-size = $ZRAM_SIZE_MIB
zram-resident-limit = $ZRAM_RESIDENT_LIMIT_MIB
compression-algorithm = lz4hc(level=3)
swap-priority = 100
EOF
chmod 0644 "$temporary_config"
mv -f -- "$temporary_config" "$config"

systemctl daemon-reload
systemctl start "$swap_unit"

apply_vm_settings
echo "Activated LiteNAS zram swap: ${ZRAM_SIZE_MIB} MiB with LZ4HC level 3 and a ${ZRAM_RESIDENT_LIMIT_MIB} MiB resident limit"
