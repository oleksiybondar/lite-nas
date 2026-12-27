#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../helpers/common.sh"

cd "$LITE_NAS_REPO_ROOT"

log.pushTask "Validating performance profiles and deployment selector"
bash "$SCRIPT_DIR/test-performance-profiles.sh"
log.popTask

log.pushTask "Testing UFW deployment rule preservation"
bash "$SCRIPT_DIR/test-ufw-deployment.sh"
log.popTask

package_roots=(
	"packaging/debian/lite-nas"
)
tmp_dir=""
tmp_package_dir=""
maintainer_scripts=()
for package_root in "${package_roots[@]}"; do
	for maintainer_script in config postinst postrm prerm; do
		if [ -f "$package_root/DEBIAN/$maintainer_script" ]; then
			maintainer_scripts+=("$package_root/DEBIAN/$maintainer_script")
		fi
	done
done

create_systemd_validation_root() {
	local systemd_root="$1"
	local binary=""
	local target=""

	# Static package analysis validates repository-owned unit files, not the
	# runner's installed LiteNAS state. The temporary root mirrors the installed
	# paths enough for systemd-analyze without depending on host files.
	mkdir -p \
		"$systemd_root/etc/systemd/system" \
		"$systemd_root/etc/lite-nas" \
		"$systemd_root/usr/bin" \
		"$systemd_root/usr/libexec/lite-nas"
	cp configs/etc/systemd/system/system-lite_nas_*.slice "$systemd_root/etc/systemd/system/"
	cp configs/etc/systemd/system/lite-nas-before-startup.service \
		"$systemd_root/etc/systemd/system/lite-nas-before-startup.service"
	cp configs/etc/lite-nas/before-startup.sh \
		"$systemd_root/etc/lite-nas/before-startup.sh"
	chmod 0700 "$systemd_root/etc/lite-nas/before-startup.sh"

	cp configs/etc/systemd/system/lite-nas-auth.service \
		"$systemd_root/etc/systemd/system/lite-nas-auth.service"
	cp configs/etc/systemd/system/lite-nas-rbac.service \
		"$systemd_root/etc/systemd/system/lite-nas-rbac.service"
	cp configs/etc/systemd/system/lite-nas-backup-restore.service \
		"$systemd_root/etc/systemd/system/lite-nas-backup-restore.service"
	cp configs/etc/systemd/system/lite-nas-system-metrics.service \
		"$systemd_root/etc/systemd/system/lite-nas-system-metrics.service"
	cp configs/etc/systemd/system/lite-nas-sensor-monitor.service \
		"$systemd_root/etc/systemd/system/lite-nas-sensor-monitor.service"
	cp configs/etc/systemd/system/lite-nas-process-metrics.service \
		"$systemd_root/etc/systemd/system/lite-nas-process-metrics.service"
	cp configs/etc/systemd/system/lite-nas-disk-metrics.service \
		"$systemd_root/etc/systemd/system/lite-nas-disk-metrics.service"
	cp configs/etc/systemd/system/lite-nas-service-metrics.service \
		"$systemd_root/etc/systemd/system/lite-nas-service-metrics.service"
	cp configs/etc/systemd/system/lite-nas-web-gateway.service \
		"$systemd_root/etc/systemd/system/lite-nas-web-gateway.service"
	cp configs/etc/systemd/system/lite-nas-file-service.service \
		"$systemd_root/etc/systemd/system/lite-nas-file-service.service"
	cp configs/etc/systemd/system/lite-nas-stream-service.service \
		"$systemd_root/etc/systemd/system/lite-nas-stream-service.service"
	cp configs/etc/systemd/system/lite-nas-system-logging-manager.service \
		"$systemd_root/etc/systemd/system/lite-nas-system-logging-manager.service"
	cp configs/etc/systemd/system/lite-nas-security-logging-manager.service \
		"$systemd_root/etc/systemd/system/lite-nas-security-logging-manager.service"
	cp configs/etc/systemd/system/lite-nas-system-email-notifier.service \
		"$systemd_root/etc/systemd/system/lite-nas-system-email-notifier.service"
	cp configs/etc/systemd/system/lite-nas-security-email-notifier.service \
		"$systemd_root/etc/systemd/system/lite-nas-security-email-notifier.service"
	cp configs/etc/systemd/system/lite-nas-resources-monitor.service \
		"$systemd_root/etc/systemd/system/lite-nas-resources-monitor.service"
	cp configs/etc/systemd/system/lite-nas-integrity.service \
		"$systemd_root/etc/systemd/system/lite-nas-integrity.service"
	cp configs/etc/systemd/system/lite-nas-mount-monitor.service "$systemd_root/etc/systemd/system/lite-nas-mount-monitor.service"
	cp configs/etc/systemd/system/lite-nas-antivirus.service "$systemd_root/etc/systemd/system/lite-nas-antivirus.service"
	cp configs/etc/systemd/system/lite-nas-antivirus-updater.service "$systemd_root/etc/systemd/system/lite-nas-antivirus-updater.service"
	cp configs/etc/systemd/system/lite-nas-antivirus-updater.timer "$systemd_root/etc/systemd/system/lite-nas-antivirus-updater.timer"
	cp configs/etc/systemd/system/lite-nas-system-service-monitor.service "$systemd_root/etc/systemd/system/lite-nas-system-service-monitor.service"
	cp configs/etc/systemd/system/lite-nas-service-watchdog.service "$systemd_root/etc/systemd/system/lite-nas-service-watchdog.service"
	cp configs/etc/systemd/system/lite-nas-services-manager.service "$systemd_root/etc/systemd/system/lite-nas-services-manager.service"
	cp configs/etc/systemd/system/lite-nas-session-manager.service "$systemd_root/etc/systemd/system/lite-nas-session-manager.service"
	cp configs/etc/systemd/system/lite-nas-journal-manager.service "$systemd_root/etc/systemd/system/lite-nas-journal-manager.service"
	cp configs/etc/systemd/system/lite-nas-usb-manager.service "$systemd_root/etc/systemd/system/lite-nas-usb-manager.service"
	cp configs/etc/systemd/system/lite-nas-log-analysis.service "$systemd_root/etc/systemd/system/lite-nas-log-analysis.service"
	cp configs/etc/systemd/system/lite-nas-network-security.service "$systemd_root/etc/systemd/system/lite-nas-network-security.service"
	local automation_unit
	for automation_unit in configs/etc/systemd/system/lite-nas-{security-automation,operational-safety-automation}{.service,-effect.socket,-effect@.service}; do
		cp "$automation_unit" "$systemd_root/etc/systemd/system/"
	done

	for binary in auth-service rbac-service system-metrics sensor-monitor process-metrics disk-metrics system-logging-manager security-logging-manager system-email-notifier security-email-notifier log-analysis security-automation operational-safety-automation; do
		printf '#!/bin/sh\nexit 0\n' >"$systemd_root/usr/libexec/lite-nas/$binary"
		chmod 0755 "$systemd_root/usr/libexec/lite-nas/$binary"
	done

	printf '#!/bin/sh\nexit 0\n' >"$systemd_root/usr/bin/true"
	chmod 0755 "$systemd_root/usr/bin/true"
	printf '#!/bin/sh\nexit 0\n' >"$systemd_root/usr/bin/docker"
	chmod 0755 "$systemd_root/usr/bin/docker"
	printf '#!/bin/sh\nexit 0\n' >"$systemd_root/usr/bin/python3"
	chmod 0755 "$systemd_root/usr/bin/python3"
	printf '#!/bin/sh\nexit 0\n' >"$systemd_root/usr/bin/test"
	chmod 0755 "$systemd_root/usr/bin/test"

	printf '[Unit]\nDescription=NATS server validation stub\n\n[Service]\nType=oneshot\nExecStart=/usr/bin/true\n' \
		>"$systemd_root/etc/systemd/system/nats-server.service"

	printf '[Unit]\nDescription=USBGuard validation stub\n\n[Service]\nType=oneshot\nExecStart=/usr/bin/true\n' \
		>"$systemd_root/etc/systemd/system/usbguard.service"

	for target in sysinit.target basic.target multi-user.target network-online.target; do
		printf '[Unit]\nDescription=Validation stub for %s\n' "$target" \
			>"$systemd_root/etc/systemd/system/$target"
	done
}

log.pushTask "Running shellcheck for Debian maintainer scripts"
log.requireCommand "shellcheck" "Run ./scripts/install-dev-dependencies.sh or scripts/ci/install-shell-dependencies.sh."
shellcheck -s sh "${maintainer_scripts[@]}"
log.popTask

log.pushTask "Validating host-manager AppArmor profiles"
log.requireCommand "apparmor_parser" "Install AppArmor and retry."
(
	profile_cache="$(mktemp -d)"
	trap 'rm -rf "$profile_cache"' EXIT
	for profile in usr.libexec.lite-nas.nats-container lite-nas-litenas-integrity-container lite-nas-usb-manager-container \
		lite-nas-system-service-monitor-container lite-nas-service-watchdog-container \
		lite-nas-services-manager-container lite-nas-service-metrics-container \
		lite-nas-session-manager-container lite-nas-mount-monitor-container lite-nas-journal-manager \
		lite-nas-backup-restore-container; do
		apparmor_parser -Q -W -L "$profile_cache" \
			-I configs/etc/apparmor.d -I /etc/apparmor.d \
			"configs/etc/apparmor.d/$profile"
	done
)
log.popTask

log.pushTask "Validating Network Security and automation AppArmor profiles"
(
	profile_cache="$(mktemp -d)"
	trap 'rm -rf "$profile_cache"' EXIT
	for profile in lite-nas-network-security lite-nas-{security-automation,operational-safety-automation}{,-effect}; do
		apparmor_parser -Q -W -L "$profile_cache" \
			-I configs/etc/apparmor.d -I /etc/apparmor.d \
			"configs/etc/apparmor.d/$profile"
	done
)
log.popTask

log.pushTask "Validating Watchdog recovery and shutdown policy"
watchdog_config="configs/etc/lite-nas/service-watchdog-policy.conf"
watchdog_unit="configs/etc/systemd/system/lite-nas-service-watchdog.service"
IFS=, read -r -a protected_units <<<"$(sed -n 's/^units=//p' "$watchdog_config")"
if [ "${#protected_units[@]}" -eq 0 ]; then
	log.error "Watchdog has no protected units"
	exit 1
fi
watchdog_after="$(sed -n 's/^After=//p' "$watchdog_unit")"
for protected_unit in "${protected_units[@]}"; do
	if [[ " $watchdog_after " != *" $protected_unit "* ]]; then
		log.error "Watchdog shutdown ordering is missing unit: $protected_unit"
		exit 1
	fi
done
(
	polkit_policy="configs/etc/polkit-1/rules.d/60-lite-nas-systemd-control.rules"
	if [ ! -f "$polkit_policy" ]; then
		log.error "Packaged systemd Polkit policy is missing"
		exit 1
	fi
	grep -Fq '["start", "stop", "restart"]' "$polkit_policy"
	grep -Fq 'subject.user === "lite-nas-services-manager"' "$polkit_policy"
	grep -Fq 'org.freedesktop.systemd1.manage-unit-files' "$polkit_policy"
	manager_file_rule=$(
		cat <<'RULE'
    if (subject.user === "lite-nas-services-manager" &&
        action.id === "org.freedesktop.systemd1.manage-unit-files") {
        return polkit.Result.YES;
    }
RULE
	)
	if [[ "$(<"$polkit_policy")" != *"$manager_file_rule"* ]]; then
		log.error "Systemd unit-file management must be restricted to the services manager"
		exit 1
	fi
	watchdog_rule="$(sed -n '/subject.user === "lite-nas-service-watchdog"/,$p' "$polkit_policy")"
	if [[ "$watchdog_rule" == *manage-unit-files* ]] ||
		grep -Fq 'recoverableUnits' "$polkit_policy"; then
		log.error "Watchdog policy must not grant unit-file management or hard-code recoverable units"
		exit 1
	fi
	grep -Fq '@:\\-]*\.service$/' "$polkit_policy"
	grep -Fq '["start", "stop"].indexOf(action.lookup("verb")) !== -1' <<<"$watchdog_rule"
	grep -Fq 'serviceUnitPattern.test(watchdogUnit)' <<<"$watchdog_rule"
)
if grep -q 'sudo' docker/services-manager/Dockerfile docker/service-watchdog/Dockerfile; then
	log.error "System management images must not retain sudo policy"
	exit 1
fi
log.popTask

if command -v nats-server >/dev/null 2>&1 && command -v openssl >/dev/null 2>&1; then
	log.pushTask "Validating NATS configuration"
	tmp_dir="$(mktemp -d)"
	trap 'rm -rf "$tmp_package_dir" "${tmp_dir:-}"' EXIT
	cp -R configs/etc/. "$tmp_dir/"
	openssl req \
		-x509 \
		-newkey rsa:2048 \
		-sha256 \
		-days 1 \
		-nodes \
		-keyout "$tmp_dir/server.key" \
		-out "$tmp_dir/server.crt" \
		-subj "/CN=lite-nas-nats-server" >/dev/null 2>&1
	cp "$tmp_dir/server.crt" "$tmp_dir/root-ca.crt"
	sed \
		-e "s|/etc/nats-server/certificates/server.crt|$tmp_dir/server.crt|g" \
		-e "s|/etc/nats-server/certificates/server.key|$tmp_dir/server.key|g" \
		-e "s|/etc/nats-server/certificates/root-ca.crt|$tmp_dir/root-ca.crt|g" \
		configs/etc/nats-server/tls.conf >"$tmp_dir/nats-server/tls.conf"
	nats-server -t -c "$tmp_dir/nats-server.conf"
	log.popTask
fi

if command -v systemd-analyze >/dev/null 2>&1; then
	log.pushTask "Validating systemd units"
	for unit in configs/etc/systemd/system/lite-nas-*.service; do
		[ "$unit" = "configs/etc/systemd/system/lite-nas-before-startup.service" ] && continue
		grep -Eq '^After=.*lite-nas-before-startup\.service([[:space:]]|$)' "$unit"
		grep -Eq '^Requires=.*lite-nas-before-startup\.service([[:space:]]|$)' "$unit"
	done
	if [ -z "${tmp_dir:-}" ]; then
		tmp_dir="$(mktemp -d)"
		trap 'rm -rf "$tmp_package_dir" "${tmp_dir:-}"' EXIT
	fi
	systemd_root="$tmp_dir/systemd-root"
	create_systemd_validation_root "$systemd_root"
	systemd-analyze verify \
		--root="$systemd_root" \
		lite-nas-before-startup.service \
		lite-nas-auth.service \
		lite-nas-rbac.service \
		lite-nas-backup-restore.service \
		lite-nas-system-logging-manager.service \
		lite-nas-security-logging-manager.service \
		lite-nas-system-email-notifier.service \
		lite-nas-security-email-notifier.service \
		lite-nas-system-metrics.service \
		lite-nas-sensor-monitor.service \
		lite-nas-process-metrics.service \
		lite-nas-disk-metrics.service \
		lite-nas-service-metrics.service \
		lite-nas-resources-monitor.service \
		lite-nas-integrity.service \
		lite-nas-mount-monitor.service \
		lite-nas-antivirus.service \
		lite-nas-antivirus-updater.service \
		lite-nas-antivirus-updater.timer \
		lite-nas-system-service-monitor.service \
		lite-nas-service-watchdog.service \
		lite-nas-services-manager.service \
		lite-nas-session-manager.service \
		lite-nas-journal-manager.service \
		lite-nas-usb-manager.service \
		lite-nas-log-analysis.service \
		lite-nas-network-security.service \
		lite-nas-security-automation.service \
		lite-nas-security-automation-effect.socket \
		lite-nas-security-automation-effect@verify.service \
		lite-nas-operational-safety-automation.service \
		lite-nas-operational-safety-automation-effect.socket \
		lite-nas-operational-safety-automation-effect@verify.service \
		lite-nas-web-gateway.service \
		lite-nas-file-service.service \
		lite-nas-stream-service.service
	log.popTask
fi

log.pushTask "Validating Debian package structure (Lintian)"
for package_root in "${package_roots[@]}"; do
	if [ -d "$package_root" ] && command -v lintian >/dev/null 2>&1; then
		# Lintian expects a .deb or a directory that looks like an unpacked package (with DEBIAN/control).
		# However, our template uses control.in and placeholders.
		# We create a temporary unpacked package structure for lintian to analyze.
		analysis_dir="$(mktemp -d)"
		mkdir -p "$analysis_dir/DEBIAN"
		sed \
			-e "s|@PACKAGE_ARCH@|amd64|g" \
			-e "s|@PACKAGE_VERSION@|0.0.0+ci|g" \
			"$package_root/DEBIAN/control.in" >"$analysis_dir/DEBIAN/control"

		# Copy other DEBIAN files if they exist
		for f in config templates postinst postrm prerm; do
			if [ -f "$package_root/DEBIAN/$f" ]; then
				cp "$package_root/DEBIAN/$f" "$analysis_dir/DEBIAN/$f"
			fi
		done

		# Copy the payload structure
		if [ -d "$package_root/usr" ]; then
			cp -a "$package_root/usr" "$analysis_dir/"
		fi

		# Compress changelog to satisfy Lintian
		if [ -f "$analysis_dir/usr/share/doc/lite-nas/changelog.Debian" ]; then
			gzip -n -9 "$analysis_dir/usr/share/doc/lite-nas/changelog.Debian"
		fi

		# Normalize permissions for Lintian (simulate dpkg-deb behavior)
		find "$analysis_dir" -type d -exec chmod 0755 {} +
		find "$analysis_dir" -type f -exec chmod 0644 {} +
		if [ -d "$analysis_dir/DEBIAN" ]; then
			# Maintainer scripts must be executable, control and templates must NOT
			find "$analysis_dir/DEBIAN" -type f -exec chmod 0755 {} +
			chmod 0644 "$analysis_dir/DEBIAN/control"
			if [ -f "$analysis_dir/DEBIAN/templates" ]; then
				chmod 0644 "$analysis_dir/DEBIAN/templates"
			fi
		fi

		# Create a minimal .deb for lintian if it doesn't support directory analysis.
		# Some lintian versions strictly require a .deb file.
		# We build a lightweight package without heavy binaries to keep analysis fast.
		log.requireCommand "dpkg-deb" "Install dpkg-deb for package analysis."
		analysis_deb="${analysis_dir}.deb"
		dpkg-deb --root-owner-group --build "$analysis_dir" "$analysis_deb" >/dev/null

		# Run lintian on the prepared .deb.
		lintian \
			--fail-on error \
			--display-experimental \
			--pedantic \
			--suppress-tags empty-binary-package \
			"$analysis_deb" || {
			res=$?
			rm -f "$analysis_deb"
			rm -rf "$analysis_dir"
			exit $res
		}
		rm -f "$analysis_deb"
		rm -rf "$analysis_dir"
	fi
done
log.popTask
