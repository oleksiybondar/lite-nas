#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "$SCRIPT_DIR/.." && pwd)"
output="$root/configs/performance-profiles"

# Render complete deployable files from the canonical 4 GB configuration.
render_profile_file() {
	local source="$1" target="$2" factor="$3"
	install -d -m 0755 -- "${target%/*}"
	awk -v factor="$factor" '
		{
			lines[NR] = $0
			if (match($0, /--memory=[0-9]+m/)) {
				ram = substr($0, RSTART + 9, RLENGTH - 10) + 0
			}
			if ($0 ~ /--memory-swap=/) explicit_swap = 1
		}
		END {
			for (i = 1; i <= NR; i++) {
				line = lines[i]
				if (match(line, /--memory=[0-9]+m/)) {
					sub(/--memory=[0-9]+m/, "--memory=" ram * factor "m", line)
					print line
					# Docker defaults to a swap allowance equal to RAM.
					if (!explicit_swap && factor != 1) {
						sub(/--memory=[0-9]+m/, "--memory-swap=" ram * (factor + 1) "m", line)
						print line
					}
					continue
				}
				if (match(line, /--memory-swap=[0-9]+m/)) {
					total = substr(line, RSTART + 14, RLENGTH - 15) + 0
					sub(/--memory-swap=[0-9]+m/, "--memory-swap=" total + ram * (factor - 1) "m", line)
				}
				if (line ~ /^MemoryHigh=[0-9]+M$/) {
					split(line, parts, "=")
					line = "MemoryHigh=" (parts[2] + 0) * factor "M"
				}
				if (line ~ /^MemoryMax=[0-9]+M$/) {
					split(line, parts, "=")
					maximum = parts[2] + 0
					# Leaf slices retain the one-MiB Docker boundary margin.
					if (leaf) maximum = (maximum - 1) * factor + 1
					else maximum *= factor
					line = "MemoryMax=" maximum "M"
				}
				print line
			}
		}
	' leaf="$([[ "$source" == *.slice && "${source##*/}" != system-lite_nas_user_facing.slice && "${source##*/}" != system-lite_nas_moments_models.slice ]] && echo 1 || echo 0)" \
		"$source" >"$target"
}

for profile in 4gb 8gb 16gb; do
	case "$profile" in
	4gb) factor=1 ;;
	8gb) factor=2 ;;
	16gb) factor=4 ;;
	esac
	for source in "$root/configs/etc/systemd/system/"*.service \
		"$root/configs/etc/systemd/system/"*.slice \
		"$root/configs/optional-containers/"*/systemd/*.service \
		"$root/configs/optional-containers/"*/systemd/*.slice; do
		if [[ "$source" != *.slice ]] && ! grep -q -- '--memory=' "$source"; then
			continue
		fi
		render_profile_file "$source" "$output/$profile/systemd/${source##*/}" "$factor"
	done
	# This service delegates Docker invocation to a hardware-aware launcher.
	install -m 0644 "$root/configs/etc/systemd/system/lite-nas-sensor-monitor.service" \
		"$output/$profile/systemd/lite-nas-sensor-monitor.service"
	render_profile_file "$root/scripts/runtime/sensor-monitor-container.sh" \
		"$output/$profile/libexec/sensor-monitor-container" "$factor"
done
