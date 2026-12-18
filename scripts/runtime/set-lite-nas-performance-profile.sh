#!/usr/bin/env bash
set -euo pipefail

profile=""
configured=0
restart=1
config=/etc/lite-nas/profile.conf
bundle=/var/lib/lite-nas/performance-profiles

# Report invalid input before touching files or invoking systemd.
usage() {
	echo 'Usage: set-lite-nas-performance-profile [4gb|8gb|16gb] [--no-restart]'
	echo '       set-lite-nas-performance-profile --configured [--no-restart]'
}

for argument in "$@"; do
	case "$argument" in
	4gb | 8gb | 16gb)
		[[ -z "$profile" ]] || {
			usage >&2
			exit 2
		}
		profile="$argument"
		;;
	--configured) configured=1 ;;
	--no-restart) restart=0 ;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		usage >&2
		exit 2
		;;
	esac
done
if ((configured)) && [[ -n "$profile" ]]; then
	usage >&2
	exit 2
fi
if ((EUID != 0)); then
	echo 'Run this command as root (sudo).' >&2
	exit 1
fi
exec 9>/run/lock/lite-nas-performance-profile.lock
flock -n 9 || {
	echo 'Another profile operation is running.' >&2
	exit 1
}

if [[ -L "$config" || (-e "$config" && ! -f "$config") ]]; then
	echo "Expected a regular configuration file: $config" >&2
	exit 1
fi
if ((configured)); then
	profile=4gb
	if [[ -f "$config" ]]; then
		profile="$(awk '
			/^[[:space:]]*([#;]|$)/ { next }
			$0 == "[performance]" && !section++ { next }
			section == 1 && /^profile=(4gb|8gb|16gb)$/ && !count++ {
				sub(/^profile=/, ""); value = $0; next
			}
			{ invalid = 1 }
			END {
				if (invalid || section != 1 || count != 1) exit 1
				print value
			}
		' "$config")" || {
			echo "Invalid profile configuration: $config" >&2
			exit 2
		}
	fi
elif [[ -z "$profile" ]]; then
	if [[ ! -t 0 ]]; then
		echo 'Supply a profile (4gb, 8gb, or 16gb) when running non-interactively.' >&2
		exit 2
	fi
	read -r -p 'Performance profile [4gb/8gb/16gb]: ' profile
fi
case "$profile" in
4gb | 8gb | 16gb) ;;
*)
	usage >&2
	exit 2
	;;
esac
[[ -d "$bundle/$profile/systemd" && -f "$bundle/$profile/libexec/sensor-monitor-container" ]] || {
	echo "Profile files are missing: $bundle/$profile" >&2
	exit 1
}

sources=()
targets=()
units=()
slices=()
for source in "$bundle/$profile/systemd/"*; do
	unit="${source##*/}"
	target="/etc/systemd/system/$unit"
	# Never install an optional service or adopt an externally managed tunnel.
	case "$unit" in
	cloudflared* | tailscaled*)
		case "$unit" in
		cloudflared*) environment=/etc/lite-nas/cloudflared-container.env ;;
		tailscaled*) environment=/etc/lite-nas/tailscale-container.env ;;
		esac
		[[ -f "$environment" ]] || continue
		;;
	postgresql* | system-lite_nas_postgresql.slice)
		[[ -f /etc/lite-nas/postgresql-container.env ]] || continue
		;;
	esac
	[[ -e "$target" || -L "$target" ]] || continue
	if [[ -L "$target" || ! -f "$target" || -L "$source" || ! -f "$source" ]]; then
		echo "Expected regular profile source and destination files: $unit" >&2
		exit 1
	fi
	case "$unit" in
	*.service) units+=("$unit") ;;
	*.slice) slices+=("$unit") ;;
	*)
		echo "Unexpected profile file: $unit" >&2
		exit 1
		;;
	esac
	if ! cmp -s -- "$source" "$target"; then
		sources+=("$source")
		targets+=("$target")
	fi
done
target=/usr/libexec/lite-nas/sensor-monitor-container
if [[ -e "$target" || -L "$target" ]]; then
	[[ -f "$target" && ! -L "$target" ]] || {
		echo "Expected a regular sensor monitor launcher: $target" >&2
		exit 1
	}
	if ! cmp -s -- "$bundle/$profile/libexec/sensor-monitor-container" "$target"; then
		sources+=("$bundle/$profile/libexec/sensor-monitor-container")
		targets+=("$target")
	fi
fi

saved="$(mktemp -d)"
active=()
active_slices=()
active_timers=()
stopped=0
committed=0

# Restore the previous files and running services if installation or startup fails.
cleanup() {
	local status=$? index
	trap - EXIT
	if ((status != 0 && !committed)); then
		echo 'Profile application failed; restoring the previous files and service state.' >&2
		set +e
		if ((stopped)); then
			if ((${#active[@]})); then systemctl stop -- "${active[@]}"; fi
			if ((${#active_slices[@]})); then systemctl stop -- "${active_slices[@]}"; fi
		fi
		for index in "${!targets[@]}"; do
			if [[ -f "$saved/$index" ]]; then
				cp -p -- "$saved/$index" "${targets[index]}"
			fi
		done
		if [[ -f "$saved/profile.conf" ]]; then
			cp -p -- "$saved/profile.conf" "$config"
		elif [[ -f "$saved/no-config" ]]; then
			rm -f -- "$config"
		fi
		if ((stopped)); then
			systemctl daemon-reload
			if ((${#active_slices[@]})); then systemctl start -- "${active_slices[@]}"; fi
			if ((${#active[@]})); then systemctl start -- "${active[@]}"; fi
			if ((${#active_timers[@]})); then systemctl start -- "${active_timers[@]}"; fi
		fi
	fi
	rm -r -- "$saved"
	exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
if [[ -f "$config" ]]; then
	cp -p -- "$config" "$saved/profile.conf"
else
	touch "$saved/no-config"
fi
for index in "${!targets[@]}"; do
	cp -p -- "${targets[index]}" "$saved/$index"
done

if ((restart && ${#targets[@]})); then
	# Include active reverse service dependencies: stopping NATS can stop them too.
	dependencies="$(systemctl list-dependencies --reverse --all --plain --no-pager -- "${units[@]}" "${slices[@]}")"
	mapfile -t candidates < <(printf '%s\n' "${units[@]}" "$dependencies" |
		awk '$1 ~ /^[A-Za-z0-9_.@:-]+\.service$/ { print $1 }' | sort -u)
	for unit in "${candidates[@]}"; do
		state="$(systemctl show --property=ActiveState --value -- "$unit")"
		case "$state" in
		active | activating | reloading) active+=("$unit") ;;
		esac
	done
	for unit in "${slices[@]}"; do
		state="$(systemctl show --property=ActiveState --value -- "$unit")"
		if [[ "$state" == active ]]; then active_slices+=("$unit"); fi
	done
	for unit in "${units[@]}"; do
		timer="${unit%.service}.timer"
		state="$(systemctl show --property=ActiveState --value -- "$timer")"
		if [[ "$state" == active ]]; then active_timers+=("$timer"); fi
	done
	stopped=1
	# One transaction lets systemd honor dependency order, including shared slices.
	if ((${#active_timers[@]})); then systemctl stop -- "${active_timers[@]}"; fi
	if ((${#active[@]})); then systemctl stop -- "${active[@]}"; fi
	if ((${#active_slices[@]})); then systemctl stop -- "${active_slices[@]}"; fi
fi
for index in "${!targets[@]}"; do
	mode=0644
	if [[ "${targets[index]}" == /usr/libexec/* ]]; then mode=0755; fi
	install -o root -g root -m "$mode" -- "${sources[index]}" "${targets[index]}"
done
if [[ ! -d /etc/lite-nas ]]; then
	install -d -o root -g root -m 0711 /etc/lite-nas
fi
printf '[performance]\nprofile=%s\n' "$profile" >"$saved/new-profile.conf"
install -o root -g root -m 0644 "$saved/new-profile.conf" "$config"
if ((restart && ${#targets[@]})); then
	systemctl daemon-reload
	if ((${#active_slices[@]})); then systemctl start -- "${active_slices[@]}"; fi
	if ((${#active[@]})); then systemctl start -- "${active[@]}"; fi
	for unit in "${active[@]}"; do
		if ! systemctl is-active --quiet -- "$unit"; then
			echo "Service did not become active after applying $profile: $unit" >&2
			exit 1
		fi
	done
	if ((${#active_timers[@]})); then systemctl start -- "${active_timers[@]}"; fi
fi
committed=1
printf 'LiteNAS performance profile: %s\n' "$profile"
