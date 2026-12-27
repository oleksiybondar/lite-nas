#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "$SCRIPT_DIR/../.." && pwd)"
temporary="$(mktemp -d)"
trap 'rm -r -- "$temporary"' EXIT

# Fail one verification point with its profile and source-file context.
assert_equal() {
	local expected="$1" actual="$2" context="$3"
	if [[ "$expected" != "$actual" ]]; then
		printf '%s: expected %s, got %s\n' "$context" "$expected" "$actual" >&2
		exit 1
	fi
}

# Verify every generated unit against the canonical configuration, not examples.
for profile in 4gb 8gb 16gb; do
	case "$profile" in
	4gb) factor=1 ;;
	8gb) factor=2 ;;
	16gb) factor=4 ;;
	esac
	for source in "$root/configs/etc/systemd/system/"*.service \
		"$root/configs/etc/systemd/system/"*.slice \
		"$root/configs/optional-containers/"*/systemd/*.service \
		"$root/configs/optional-containers/"*/systemd/*.slice \
		"$root/scripts/runtime/sensor-monitor-container.sh"; do
		if [[ "$source" == *.slice ]]; then
			target="$root/configs/performance-profiles/$profile/systemd/${source##*/}"
			high="$(sed -n 's/^MemoryHigh=\([0-9]*\)M$/\1/p' "$source")"
			maximum="$(sed -n 's/^MemoryMax=\([0-9]*\)M$/\1/p' "$source")"
			swap="$(sed -n 's/^MemorySwapMax=//p' "$source")"
			if [[ -n "$high" ]]; then
				assert_equal "$((high * factor))M" "$(sed -n 's/^MemoryHigh=//p' "$target")" "$profile $source MemoryHigh"
			fi
			if [[ "${source##*/}" == system-lite_nas_user_facing.slice || "${source##*/}" == system-lite_nas_moments_models.slice ]]; then
				expected=$((maximum * factor))
			else
				expected=$(((maximum - 1) * factor + 1))
			fi
			assert_equal "${expected}M" "$(sed -n 's/^MemoryMax=//p' "$target")" "$profile $source MemoryMax"
			assert_equal "$swap" "$(sed -n 's/^MemorySwapMax=//p' "$target")" "$profile $source MemorySwapMax"
			continue
		fi
		ram="$(sed -n 's/.*--memory=\([0-9]*\)m.*/\1/p' "$source")"
		[[ -n "$ram" ]] || continue
		total="$(sed -n 's/.*--memory-swap=\([0-9]*\)m.*/\1/p' "$source")"
		total="${total:-$((ram * 2))}"
		target="$root/configs/performance-profiles/$profile/systemd/${source##*/}"
		if [[ "$source" == *.sh ]]; then
			target="$root/configs/performance-profiles/$profile/libexec/sensor-monitor-container"
		fi
		new_ram="$(sed -n 's/.*--memory=\([0-9]*\)m.*/\1/p' "$target")"
		new_total="$(sed -n 's/.*--memory-swap=\([0-9]*\)m.*/\1/p' "$target")"
		new_total="${new_total:-$((new_ram * 2))}"
		assert_equal "$((ram * factor))" "$new_ram" "$profile $source RAM"
		assert_equal "$((total - ram))" "$((new_total - new_ram))" "$profile $source swap allowance"
		if [[ "$profile" == 4gb ]]; then
			cmp -- "$source" "$target"
		fi
	done
done

# Every installed Auth Service profile must forward PAM diagnostics to the host.
for profile in 4gb 8gb 16gb; do
	unit="$root/configs/performance-profiles/$profile/systemd/lite-nas-auth.service"
	assert_equal 1 "$(grep -Fc -- '--mount type=bind,source=/dev/log,target=/dev/log,readonly' "$unit")" "$profile PAM audit socket"
done

# Check each container's actual cgroup parent, not the Docker launcher.
for unit_dir in "$root/configs/etc/systemd/system" "$root/configs/performance-profiles/"{4gb,8gb,16gb}/systemd; do
	for service in file-service stream-service; do
		slice="system-lite_nas_${service//-/_}.slice"
		assert_equal "200%" "$(sed -n 's/^CPUQuota=//p' "$unit_dir/$slice")" "$unit_dir $service CPU quota"
		assert_equal "100" "$(sed -n 's/^CPUWeight=//p' "$unit_dir/$slice")" "$unit_dir $service CPU weight"
		assert_equal "1" "$(grep -Fc -- "--cgroup-parent=$slice " "$unit_dir/lite-nas-$service.service")" "$unit_dir $service cgroup parent"
	done
done

# Keep model workers from consuming unbounded CPU/swap or reloading endlessly
# after an OOM; systemd and session resources remain prioritized separately.
model_slice="$root/configs/etc/systemd/system/system-lite_nas_moments_models.slice"
assert_equal "100%" "$(sed -n 's/^CPUQuota=//p' "$model_slice")" "Moments model CPU quota"
assert_equal "512M" "$(sed -n 's/^MemorySwapMax=//p' "$model_slice")" "Moments model swap cap"
assert_equal "10" "$(sed -n 's/^IOWeight=//p' "$model_slice")" "Moments model I/O weight"
for profile in 4gb 8gb 16gb; do
	assert_equal "100%" "$(sed -n 's/^CPUQuota=//p' "$root/configs/performance-profiles/$profile/systemd/system-lite_nas_moments_models.slice")" "$profile model CPU quota"
	assert_equal "10" "$(sed -n 's/^IOWeight=//p' "$root/configs/performance-profiles/$profile/systemd/system-lite_nas_moments_models.slice")" "$profile model I/O weight"
	assert_equal "512M" "$(sed -n 's/^MemorySwapMax=//p' "$root/configs/performance-profiles/$profile/systemd/system-lite_nas_moments_models.slice")" "$profile model swap cap"
	for worker in captions translate vectors; do
		unit="$root/configs/performance-profiles/$profile/systemd/lite-nas-moments-$worker.service"
		assert_equal "no" "$(sed -n 's/^Restart=//p' "$unit")" "$profile $worker restart policy"
		assert_equal "1" "$(grep -Fc -- '--oom-score-adj=500' "$unit")" "$profile $worker OOM priority"
	done
done
assert_equal "1000" "$(sed -n 's/^CPUWeight=//p' "$root/configs/etc/systemd/system/user.slice.d/50-lite-nas-recovery.conf")" "SSH session CPU priority"
assert_equal "128M" "$(sed -n 's/^MemoryMin=//p' "$root/configs/etc/systemd/system/user.slice.d/50-lite-nas-recovery.conf")" "SSH session memory reserve"
assert_equal "32M" "$(sed -n 's/^MemoryMin=//p' "$root/configs/etc/systemd/system/ssh.service.d/50-lite-nas-recovery.conf")" "SSH daemon memory reserve"

# Keep CLI execution completely inside a fixture tree, including root-only paths.
fixture="$temporary/host"
mkdir -p "$fixture"/{etc/lite-nas,etc/systemd/system,usr/libexec/lite-nas,var/lib/lite-nas,run/lock,bin}
cp -R "$root/configs/performance-profiles" "$fixture/var/lib/lite-nas/"
sed -e "s|/etc/|$fixture/etc/|g" \
	-e "s|/var/lib/|$fixture/var/lib/|g" \
	-e "s|/usr/libexec/|$fixture/usr/libexec/|g" \
	-e "s|/run/lock/|$fixture/run/lock/|g" \
	-e 's/if ((EUID != 0)); then/if false; then/' \
	"$root/scripts/runtime/set-lite-nas-performance-profile.sh" >"$temporary/selector.sh"
export PROFILE_TEST_HOST="$fixture"
PROFILE_TEST_INSTALL="$(command -v install)"
export PROFILE_TEST_INSTALL
export PATH="$fixture/bin:$PATH"
cat >"$fixture/bin/install" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
arguments=()
while (($#)); do
	case "$1" in
	-o | -g) shift 2 ;;
	*) arguments+=("$1"); shift ;;
	esac
done
exec "$PROFILE_TEST_INSTALL" "${arguments[@]}"
SH
cat >"$fixture/bin/systemctl" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >>"$PROFILE_TEST_HOST/systemctl.log"
case "$1" in
list-dependencies) echo dependent.service ;;
show)
	case "${*: -1}" in
	*.timer | lite-nas-moments-vectors.service) echo inactive ;;
	*) echo active ;;
	esac
	;;
start)
	if [[ -f "$PROFILE_TEST_HOST/fail-start" ]]; then
		rm -- "$PROFILE_TEST_HOST/fail-start"
		exit 1
	fi
	;;
esac
SH
chmod +x "$fixture/bin/install" "$fixture/bin/systemctl"
touch "$fixture/systemctl.log"

# Install a small representative host; the uninstalled optional units must stay absent.
for unit in lite-nas-auth.service lite-nas-moments-vectors.service system-lite_nas_user_facing.slice \
	system-lite_nas_user_facing-auth.slice system-lite_nas_moments_models-vectors.slice; do
	cp "$root/configs/performance-profiles/4gb/systemd/$unit" "$fixture/etc/systemd/system/$unit"
done
cp "$root/configs/performance-profiles/4gb/libexec/sensor-monitor-container" "$fixture/usr/libexec/lite-nas/"
bash "$temporary/selector.sh" 8gb --no-restart
assert_equal "" "$(cat "$fixture/systemctl.log")" "no-restart performs no systemd operations"
assert_equal "profile=8gb" "$(tail -1 "$fixture/etc/lite-nas/profile.conf")" "explicit selection is persisted"

# A missing configuration uses 4gb and does not install optional containers.
rm "$fixture/etc/lite-nas/profile.conf"
bash "$temporary/selector.sh" --configured --no-restart
cmp "$root/configs/performance-profiles/4gb/systemd/lite-nas-auth.service" "$fixture/etc/systemd/system/lite-nas-auth.service"
assert_equal false "$([[ -e "$fixture/etc/systemd/system/postgresql-docker.service" ]] && echo true || echo false)" "optional PostgreSQL remains absent"

# Installed LiteNAS-owned optional containers participate in subsequent switches.
for service in postgresql cloudflared tailscale; do
	touch "$fixture/etc/lite-nas/$service-container.env"
done
for unit in postgresql-docker.service system-lite_nas_postgresql.slice \
	cloudflared-docker.service cloudflared.slice tailscaled.service tailscaled.slice; do
	cp "$root/configs/performance-profiles/4gb/systemd/$unit" "$fixture/etc/systemd/system/$unit"
done

# A switch includes active dependent services, but not inactive model workers.
bash "$temporary/selector.sh" 16gb
grep -q 'start -- .*dependent.service' "$fixture/systemctl.log"
if grep -q '^start -- .*lite-nas-moments-vectors.service' "$fixture/systemctl.log"; then
	echo 'An inactive model worker was started.' >&2
	exit 1
fi
for unit in postgresql-docker.service system-lite_nas_postgresql.slice \
	cloudflared-docker.service cloudflared.slice tailscaled.service tailscaled.slice; do
	cmp "$root/configs/performance-profiles/16gb/systemd/$unit" "$fixture/etc/systemd/system/$unit"
done

# Reapplying persisted selection repairs service files overwritten by deployment.
cp "$root/configs/performance-profiles/4gb/systemd/lite-nas-auth.service" "$fixture/etc/systemd/system/lite-nas-auth.service"
bash "$temporary/selector.sh" --configured --no-restart
cmp "$root/configs/performance-profiles/16gb/systemd/lite-nas-auth.service" "$fixture/etc/systemd/system/lite-nas-auth.service"

# A failed startup restores both profile selection and managed files.
touch "$fixture/fail-start"
if bash "$temporary/selector.sh" 8gb; then
	echo 'Expected startup failure was not reported.' >&2
	exit 1
fi
assert_equal "profile=16gb" "$(tail -1 "$fixture/etc/lite-nas/profile.conf")" "failed switch restores selection"
cmp "$root/configs/performance-profiles/16gb/systemd/lite-nas-auth.service" "$fixture/etc/systemd/system/lite-nas-auth.service"

# Bad arguments and malformed persisted selections must fail without systemd effects.
for argument in --memory=1m ../8gb 32gb; do
	if bash "$temporary/selector.sh" "$argument"; then
		echo "Accepted invalid argument: $argument" >&2
		exit 1
	fi
done
printf '[performance]\nprofile=32gb\n' >"$fixture/etc/lite-nas/profile.conf"
if bash "$temporary/selector.sh" --configured; then
	echo 'Accepted malformed persisted profile.' >&2
	exit 1
fi
echo 'Performance profile checks passed.'
