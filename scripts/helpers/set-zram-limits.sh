#!/bin/sh
set -eu

config=/etc/systemd/zram-generator.conf.d/90-litenas.conf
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

# The generator runs before this service at boot. Stage changes for its
# next run without resetting active swap or adopting unrelated devices.
active=0
for size_file in /sys/block/zram*/disksize; do
	[ -r "$size_file" ] || continue
	read -r device_size <"$size_file"
	[ "$device_size" = 0 ] && continue
	if [ "$size_file" = /sys/block/zram0/disksize ] &&
		[ -f "/run/systemd/generator/$swap_unit" ] &&
		systemctl is-active --quiet "$swap_unit"; then
		active=1
	else
		echo "A configured zram device already exists; leaving it in place"
		exit 0
	fi
done

marker='# Managed by LiteNAS via /etc/lite-nas/zram.env'
for local_config in /etc/systemd/zram-generator.conf /etc/systemd/zram-generator.conf.d/*.conf \
	/run/systemd/zram-generator.conf /run/systemd/zram-generator.conf.d/*.conf; do
	[ -e "$local_config" ] || [ -L "$local_config" ] || continue
	if [ ! -L "$local_config" ] && [ -f "$local_config" ]; then
		if [ "$local_config" = "$config" ] && grep -Fxq "$marker" "$config"; then
			continue
		fi
		# Earlier LiteNAS packages wrote this drop-in under /run.
		if [ "$local_config" = /run/systemd/zram-generator.conf.d/90-litenas.conf ] &&
			grep -Eq '^compression-algorithm = lz4hc\(level=(2|3)\)$' "$local_config"; then
			continue
		fi
	fi
	echo "Preserving local zram configuration: $local_config"
	exit 0
done

install -d -m 0755 "${config%/*}"
temporary_config=$(mktemp "${config}.XXXXXX")
trap 'rm -f -- "$temporary_config"' EXIT
cat >"$temporary_config" <<EOF
$marker
[zram0]
zram-size = $ZRAM_SIZE_MIB
zram-resident-limit = $ZRAM_RESIDENT_LIMIT_MIB
compression-algorithm = lz4hc(level=2)
swap-priority = 100
EOF
if [ "$active" = 1 ]; then
	apply_vm_settings
	if cmp -s "$temporary_config" "$config"; then
		echo "Generated zram swap is active; LiteNAS settings are staged for boot"
		exit 0
	fi
fi
chmod 0644 "$temporary_config"
mv -f -- "$temporary_config" "$config"

if [ "$active" = 1 ]; then
	echo "Keeping active swap; reboot to apply LiteNAS zram settings from $config"
	exit 0
fi

systemctl daemon-reload
systemctl start "$swap_unit"

apply_vm_settings
echo "Activated LiteNAS zram swap: ${ZRAM_SIZE_MIB} MiB with LZ4HC level 2 and a ${ZRAM_RESIDENT_LIMIT_MIB} MiB resident limit"
