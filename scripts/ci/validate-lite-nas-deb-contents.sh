#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../helpers/logger.sh"

cd "$(git rev-parse --show-toplevel)"

if [ "$#" -ne 2 ]; then
	log.error "Usage: scripts/ci/validate-lite-nas-deb-contents.sh <package.deb> <amd64|arm64>"
	exit 64
fi

package_path="$1"
target_arch="$2"

if [ ! -f "$package_path" ]; then
	log.error "Missing package file: $package_path"
	exit 1
fi

package_path="$(realpath "$package_path")"

case "$target_arch" in
amd64 | arm64) ;;
*)
	log.error "Unsupported architecture: $target_arch"
	exit 64
	;;
esac

log.requireCommand "dpkg-deb" "Install dpkg-deb and retry."

temp_dir="$(mktemp -d)"
trap 'rm -rf "$temp_dir"' EXIT

package_root="$temp_dir/package-root"
package_control="$temp_dir/package-control"
checks_passed=0
packaged_config_root="usr/libexec/lite-nas/configs/etc"

assert_cmd() {
	local description="$1"
	shift

	log.info "CHECK: $description"
	if "$@"; then
		log.info "PASS: $description"
		checks_passed=$((checks_passed + 1))
		return 0
	fi

	log.error "FAIL: $description"
	log.error "Command: $*"
	exit 1
}

assert_file() {
	local path="$1"
	test -f "$package_root/$path"
}

assert_file_absent() {
	local path="$1"
	test ! -e "$package_root/$path"
}

assert_no_python_cache() {
	! find "$package_root/usr/libexec/lite-nas" \( -type d -name __pycache__ -o -type f -name '*.pyc' \) -print -quit | grep -q .
}

assert_file_contains() {
	local path="$1"
	local expected_line="$2"
	grep -Fq -- "$expected_line" "$package_root/$path"
}

assert_file_lacks() {
	local path="$1"
	local forbidden_line="$2"
	! grep -Fq -- "$forbidden_line" "$package_root/$path"
}

assert_dir() {
	local path="$1"
	test -d "$package_root/$path"
}

assert_executable() {
	local path="$1"
	test -x "$package_root/$path"
}

assert_symlink_target() {
	local path="$1"
	local expected_target="$2"
	test -L "$package_root/$path"
	test "$(readlink "$package_root/$path")" = "$expected_target"
}

assert_control_contains() {
	local field="$1"
	local expected="$2"
	dpkg-deb -f "$package_path" "$field" | grep -Fqx "$expected"
}

assert_depends_contains() {
	local expected="$1"
	dpkg-deb -f "$package_path" Depends | grep -Fq "$expected"
}

assert_depends_not_contains() {
	local unexpected="$1"
	! dpkg-deb -f "$package_path" Depends | grep -Fq "$unexpected"
}

assert_image_archive_tag() {
	local archive="$1"
	local image="$2"

	tar --extract --to-stdout --occurrence --file="$archive" manifest.json |
		grep -F "\"$image\"" >/dev/null
}

log.pushTask "Validating LiteNAS Debian package contents for ${target_arch}"
dpkg-deb -x "$package_path" "$package_root"
dpkg-deb -e "$package_path" "$package_control"

assert_cmd "package architecture matches ${target_arch}" assert_control_contains Architecture "$target_arch"
assert_cmd "package name is lite-nas" assert_control_contains Package "lite-nas"

package_version="$(dpkg-deb -f "$package_path" Version)"
image_version="${package_version//[~+:]/-}"
for image_archive in "$package_root"/usr/libexec/lite-nas/*-image.tar; do
	image_name="${image_archive##*/}"
	image_name="${image_name%-image.tar}"
	assert_cmd "$image_name image archive uses the package version" \
		assert_image_archive_tag "$image_archive" "lite-nas/$image_name:$image_version"
done
assert_cmd "auth systemd unit uses the packaged image" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-auth.service" \
	"Environment=AUTH_SERVICE_IMAGE=lite-nas/auth-service:$image_version"
assert_cmd "Nginx deployment reads the shared image version" \
	assert_file_contains usr/libexec/lite-nas/scripts/deploy/nginx-container.sh \
	"image=\"lite-nas/nginx:\$(packageVersion.serviceImageTag)\""
assert_cmd "packaged launchers record the Debian image version" \
	assert_file_contains usr/libexec/lite-nas/scripts/config/docker-image-version "$image_version"
assert_cmd "optional Docker updaters record the Debian image version" \
	assert_file_contains usr/libexec/lite-nas/configs/optional-containers/image-version "$image_version"

assert_cmd "package depends on iproute2 for Network Manager" assert_depends_contains iproute2
assert_cmd "network manager command executable is packaged" assert_executable usr/libexec/lite-nas/network-managers
for manager in network-manager firewall-manager; do
	assert_cmd "$manager archive is packaged" assert_file "usr/libexec/lite-nas/$manager-image.tar"
	assert_cmd "$manager service is packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-$manager.service"
	assert_cmd "$manager command socket is packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-$manager-command.socket"
	assert_cmd "$manager command service is packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-$manager-command@.service"
done
assert_cmd "network management UI is packaged" assert_file usr/share/lite-nas/network-management/index.html
assert_cmd "network management Nginx snippet is packaged" assert_file usr/share/lite-nas/network-management/nginx/network-management.conf
assert_cmd "package deploy loads network management archives" \
	assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh \
	"deploy.networkManagement.installServices \"\$PACKAGE_ROOT/network-managers\" \"\$PACKAGE_ROOT\""
assert_cmd "package deploy starts network management services" \
	assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'deploy.networkManagement.startServices'

assert_cmd "package does not depend on a separate File Explorer package" \
	assert_depends_not_contains "lite-nas-file-explorer"
assert_cmd "package does not depend on host postfix" assert_depends_not_contains "postfix"
assert_cmd "package does not depend on host NATS" assert_depends_not_contains "nats-server"
assert_cmd "package depends on sudo" assert_depends_contains "sudo"
assert_cmd "package depends on AppArmor" assert_depends_contains "apparmor"
assert_cmd "package does not depend on host FFmpeg" assert_depends_not_contains "ffmpeg"
assert_cmd "package does not depend on host HEIC decoder" assert_depends_not_contains "libheif-examples"
assert_cmd "package does not depend on host HEIC HEVC plugin" assert_depends_not_contains "libheif-plugin-libde265"
assert_cmd "package does not install a host PyTorch runtime for model containers" assert_depends_not_contains "python3-torch"
assert_cmd "package does not install a host ONNX runtime for model containers" assert_depends_not_contains "python3-onnxruntime"
assert_cmd "package depends on aide" assert_depends_contains "aide"
assert_cmd "package depends on ClamAV" assert_depends_contains "clamav"
assert_cmd "package depends on USBGuard" assert_depends_contains "usbguard"
assert_cmd "package depends on rsyslog" assert_depends_contains "rsyslog"
assert_cmd "package depends on Polkit" assert_depends_contains "polkitd"
assert_cmd "package includes postinst maintainer script" test -f "$package_control/postinst"
assert_cmd "postinst invokes package runtime" grep -Fq "\"\$DEPLOY_RUNTIME_SCRIPT\" --mode \"\$mode\" \"\$@\"" "$package_control/postinst"

for profile in 4gb 8gb 16gb; do
	assert_cmd "$profile packaged Auth Service profile forwards PAM diagnostics" \
		assert_file_contains "usr/libexec/lite-nas/configs/performance-profiles/$profile/systemd/lite-nas-auth.service" \
		'--mount type=bind,source=/dev/log,target=/dev/log,readonly'
	assert_cmd "$profile sensor launcher is packaged" \
		assert_file "usr/libexec/lite-nas/configs/performance-profiles/$profile/libexec/sensor-monitor-container"
done
assert_cmd "performance profile selector is packaged" \
	assert_executable usr/libexec/lite-nas/scripts/runtime/set-lite-nas-performance-profile.sh
assert_cmd "postinst runtime applies the saved performance profile" \
	assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh \
	'/usr/sbin/set-lite-nas-performance-profile --configured'
assert_cmd "performance selection is backed up" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/performance-profile.conf" \
	'path=/etc/lite-nas/profile.conf'

assert_cmd "ARC service is packaged under its existing unit name" \
	assert_file_contains "$packaged_config_root/systemd/system/zfs-arc-limits.service" '/etc/lite-nas/zfs/arc.env'
assert_cmd "zram service is packaged" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-zram-manager.service" '/etc/lite-nas/zram.env'
assert_cmd "ARC settings are backed up" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/zfs-arc-limits.conf" 'path=/etc/lite-nas/zfs/arc.env'
assert_cmd "zram settings are backed up" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/zram-manager.conf" 'path=/etc/lite-nas/zram.env'
assert_cmd "ARC defaults and helper are packaged" \
	assert_file_contains usr/libexec/lite-nas/scripts/config/zfs-arc.env 'ARC_MAX=134217728'
assert_cmd "zram defaults are packaged" \
	assert_file_contains usr/libexec/lite-nas/scripts/config/zram.env 'ZRAM_SIZE_MIB=6144'
assert_cmd "zram resident limit is packaged" \
	assert_file_contains usr/libexec/lite-nas/scripts/config/zram.env 'ZRAM_RESIDENT_LIMIT_MIB=2048'
assert_cmd "ARC helper is executable" assert_executable usr/libexec/lite-nas/scripts/helpers/set-zfs-arc-limits.sh
assert_cmd "zram helper is executable" assert_executable usr/libexec/lite-nas/scripts/helpers/set-zram-limits.sh
assert_cmd "zram uses LZ4HC level 2" \
	assert_file_contains usr/libexec/lite-nas/scripts/helpers/set-zram-limits.sh 'compression-algorithm = lz4hc(level=2)'

assert_cmd "auth-service host binary omitted" assert_file_absent usr/libexec/lite-nas/auth-service
assert_cmd "auth-service image packaged" assert_file usr/libexec/lite-nas/auth-service-image.tar
assert_cmd "auth container unit packaged" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-auth.service" 'apparmor=lite-nas-auth-container'
assert_cmd "auth container AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.auth-container"
for containerized_service in \
	rbac-service system-email-notifier security-email-notifier \
	system-logging-manager security-logging-manager \
	system-metrics network-metrics process-metrics disk-metrics sensor-monitor log-analysis; do
	assert_cmd "$containerized_service image packaged" \
		assert_file "usr/libexec/lite-nas/$containerized_service-image.tar"
	assert_cmd "$containerized_service host binary omitted" \
		assert_file_absent "usr/libexec/lite-nas/$containerized_service"
	assert_cmd "$containerized_service AppArmor profile packaged" \
		assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.$containerized_service"
	assert_cmd "$containerized_service unit selects its AppArmor profile" \
		assert_file_contains "$packaged_config_root/systemd/system/lite-nas-$containerized_service.service" \
		"apparmor=lite-nas-$containerized_service"
	assert_cmd "$containerized_service identity backup target packaged" \
		assert_file_contains "$packaged_config_root/lite-nas/backup.d/$containerized_service.conf" \
		"path=/etc/lite-nas/$containerized_service.env"
done
assert_cmd "rbac-service image packaged" assert_file usr/libexec/lite-nas/rbac-service-image.tar
assert_cmd "rbac-service host binary omitted" assert_file_absent usr/libexec/lite-nas/rbac-service
assert_cmd "rbac-service host prefix defaults to native root" \
	assert_file_contains "$packaged_config_root/lite-nas/rbac-service.conf" 'host_prefix=/'
assert_cmd "rbac-service policy query sudoers rule packaged" \
	assert_file_contains "$packaged_config_root/sudoers.d/lite-nas-rbac" \
	'/usr/bin/sudo -n -ll -U *'
assert_cmd "rbac-service transport identity backup target packaged" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/rbac-service.conf" \
	'path=/etc/lite-nas/certificates/transport/lite-nas-rbac-service'
assert_cmd "rbac-service image load wired into package deployment" \
	assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh \
	"deploy.rbacService.deploy \"\" 0 \"\$PACKAGE_ROOT/rbac-service-image.tar\""
assert_cmd "antivirus host binary omitted" assert_file_absent usr/libexec/lite-nas/antivirus
assert_cmd "antivirus image packaged" assert_file usr/libexec/lite-nas/antivirus-image.tar
assert_cmd "antivirus container profile packaged" \
	assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.antivirus-container"
assert_cmd "antivirus updater profile packaged" \
	assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.antivirus-updater"
assert_cmd "antivirus unit selects container profile" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-antivirus.service" \
	'apparmor=lite-nas-antivirus-container'
assert_cmd "antivirus updater unit selects container profile" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-antivirus-updater.service" \
	'apparmor=lite-nas-antivirus-updater'
assert_cmd "antivirus updater timer packaged" \
	assert_file "$packaged_config_root/systemd/system/lite-nas-antivirus-updater.timer"
assert_cmd "antivirus ClamAV configuration backup target packaged" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/antivirus.conf" \
	"path=/etc/clamav"
assert_cmd "antivirus identity backup target packaged" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/antivirus.conf" \
	"path=/etc/lite-nas/antivirus.env"
assert_cmd "antivirus updater identity backup target packaged" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/antivirus.conf" \
	"path=/etc/lite-nas/antivirus-updater.env"
assert_cmd "antivirus updater timer enabled after package deployment" \
	assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh \
	'deploy.enableAndRefreshService "lite-nas-antivirus-updater.timer"'
assert_cmd "process-metrics image packaged" assert_file usr/libexec/lite-nas/process-metrics-image.tar
assert_cmd "process-metrics host binary omitted" assert_file_absent usr/libexec/lite-nas/process-metrics
assert_cmd "disk-metrics image packaged" assert_file usr/libexec/lite-nas/disk-metrics-image.tar
assert_cmd "disk-metrics host binary omitted" assert_file_absent usr/libexec/lite-nas/disk-metrics
assert_cmd "resources-monitor image packaged" assert_file usr/libexec/lite-nas/resources-monitor-image.tar
assert_cmd "resources-monitor host binary omitted" assert_file_absent usr/libexec/lite-nas/resources-monitor
assert_cmd "resources-monitor unit selects its AppArmor profile" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-resources-monitor.service" 'apparmor=lite-nas-resources-monitor'
assert_cmd "resources-monitor identity backup target packaged" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/resources-monitor.conf" 'path=/etc/lite-nas/resources-monitor.env'
assert_cmd "litenas-integrity image packaged" assert_file usr/libexec/lite-nas/litenas-integrity-image.tar
assert_cmd "usb-manager image packaged" assert_file usr/libexec/lite-nas/usb-manager-image.tar
assert_cmd "litenas-integrity host executable omitted" assert_file_absent usr/libexec/lite-nas/litenas-integrity
assert_cmd "usb-manager host executable omitted" assert_file_absent usr/libexec/lite-nas/usb-manager
assert_cmd "log-analysis config packaged" assert_file "$packaged_config_root/lite-nas/log-analysis.conf"
assert_cmd "log-analysis unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-log-analysis.service"
assert_cmd "log-analysis AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.log-analysis"
for service in system-service-monitor service-watchdog services-manager service-metrics session-manager mount-monitor; do
	assert_cmd "$service image packaged" assert_file "usr/libexec/lite-nas/$service-image.tar"
	assert_cmd "$service config packaged" assert_file "$packaged_config_root/lite-nas/$service.conf"
	assert_cmd "$service unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-$service.service"
	assert_cmd "$service container profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-$service-container"
	assert_cmd "$service unit uses host user namespace" \
		assert_file_contains "$packaged_config_root/systemd/system/lite-nas-$service.service" '--userns host'
	assert_cmd "$service unit uses container AppArmor profile" \
		assert_file_contains "$packaged_config_root/systemd/system/lite-nas-$service.service" "--security-opt=apparmor=lite-nas-$service-container"
	if [[ "$service" != service-metrics && "$service" != mount-monitor ]]; then
		assert_cmd "$service unit mounts host systemd boot marker read-only" \
			assert_file_contains "$packaged_config_root/systemd/system/lite-nas-$service.service" \
			'--volume /run/systemd/system:/run/systemd/system:ro'
		assert_cmd "$service AppArmor profile permits systemd boot marker access" \
			assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-$service-container" \
			'/run/systemd/system/ r,'
	fi
	assert_cmd "$service identity backup target packaged" \
		assert_file_contains "$packaged_config_root/lite-nas/backup.d/$service.conf" "path=/etc/lite-nas/$service.env"
	assert_cmd "$service Log Analysis rules packaged" \
		assert_file "$packaged_config_root/lite-nas/log-analysis/rules.d/$service.json"
	assert_cmd "$service file logging forwarded" \
		assert_file_contains "$packaged_config_root/rsyslog.d/30-lite-nas-log-analysis.conf" "Tag=\"lite-nas-$service\""
	assert_cmd "$service rsyslog tag selected" \
		assert_file_contains "$packaged_config_root/rsyslog.d/30-lite-nas-log-analysis.conf" "\$programname == \"lite-nas-$service\""
	assert_cmd "$service log is readable by rsyslog" \
		assert_file_contains "$packaged_config_root/apparmor.d/rsyslog.d/lite-nas-log-analysis" "/var/log/lite-nas/$service.log r,"
	assert_cmd "$service host executable omitted" assert_file_absent "usr/libexec/lite-nas/$service"
done
assert_cmd "system-service-monitor can execute systemctl" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-system-service-monitor-container" \
	'/usr/bin/systemctl ix,'
assert_cmd "services-manager can subscribe to RPC reply inboxes" \
	assert_file_contains "$packaged_config_root/nats-server/authorization.conf" \
	'subscribe: ["_INBOX.>", "services-manager.rpc.list", "services-manager.rpc.start", "services-manager.rpc.stop", "services-manager.rpc.restart", "services-manager.rpc.enable", "services-manager.rpc.disable", "services-manager.rpc.watchdog.get", "services-manager.rpc.watchdog.update"]'
assert_cmd "Log Analysis rules packaged" assert_file "$packaged_config_root/lite-nas/log-analysis/rules.d/common.json"
assert_cmd "rule drop-in migration helper packaged" assert_file usr/libexec/lite-nas/scripts/deploy/migrate-rule-dropins.py
assert_cmd "Log Analysis binds its private bridge address" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-log-analysis.service" 'LITE_NAS_LOG_ANALYSIS_LISTEN=172.30.80.2:1514'
assert_cmd "Log Analysis bridge setup packaged" assert_executable usr/libexec/lite-nas/scripts/deploy/log-analysis-network.sh
assert_cmd "obsolete Log Analysis socket unit omitted" assert_file_absent "$packaged_config_root/systemd/system/lite-nas-log-analysis.socket"
assert_cmd "Log Analysis rsyslog forwarding packaged" assert_file "$packaged_config_root/rsyslog.d/30-lite-nas-log-analysis.conf"
assert_cmd "antivirus Log Analysis drop-in packaged" \
	assert_file "$packaged_config_root/lite-nas/log-analysis/rules.d/antivirus.json"
assert_cmd "antivirus rsyslog forwarding packaged" \
	assert_file_contains "$packaged_config_root/rsyslog.d/30-lite-nas-log-analysis.conf" 'Tag="lite-nas-antivirus"'
assert_cmd "rsyslogd Log Analysis AppArmor include packaged" assert_file "$packaged_config_root/apparmor.d/rsyslog.d/lite-nas-log-analysis"
assert_cmd "Mount Monitor uses the host PID 1 mount table read-only" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-mount-monitor.service" \
	'type=bind,src=/proc/1/mountinfo,dst=/mnt/host/mountinfo,readonly'
assert_cmd "Services Manager legacy host sudoers omitted" \
	assert_file_absent "$packaged_config_root/sudoers.d/lite-nas-services-manager"
assert_cmd "Watchdog legacy host sudoers omitted" \
	assert_file_absent "$packaged_config_root/sudoers.d/lite-nas-service-watchdog"
assert_cmd "Watchdog policy packaged" \
	assert_file "$packaged_config_root/lite-nas/service-watchdog-policy.conf"
assert_cmd "legacy unit-file control socket omitted" \
	assert_file_absent "$packaged_config_root/systemd/system/lite-nas-systemd-unit-file-control.socket"
assert_cmd "legacy unit-file control service omitted" \
	assert_file_absent "$packaged_config_root/systemd/system/lite-nas-systemd-unit-file-control@.service"
assert_cmd "legacy unit-file control profile omitted" \
	assert_file_absent "$packaged_config_root/apparmor.d/lite-nas-systemd-unit-file-control"
assert_cmd "legacy unit-file helper source omitted" \
	assert_file_absent usr/libexec/lite-nas/scripts/helpers/systemd-unit-file-control.py
assert_cmd "Services Manager writes the dedicated Watchdog policy mount" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-services-manager.service" \
	"/etc/lite-nas/service-watchdog-policy:/etc/lite-nas/service-watchdog-policy:rw"
assert_cmd "Watchdog reads its policy mount read-only" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-service-watchdog.service" \
	"/etc/lite-nas/service-watchdog-policy:/etc/lite-nas/service-watchdog-policy:ro"
assert_cmd "systemd Polkit policy packaged" \
	assert_file "$packaged_config_root/polkit-1/rules.d/60-lite-nas-systemd-control.rules"
assert_cmd "manager deploy initializes the dedicated Watchdog policy" \
	assert_file_contains usr/libexec/lite-nas/scripts/deploy/systemd-management-services.sh \
	"deploy.systemdManagementServices.initializeWatchdogPolicy"
assert_cmd "manager deploy installs packaged Polkit policy" \
	assert_file_contains usr/libexec/lite-nas/scripts/deploy/systemd-management-services.sh \
	"/etc/polkit-1/rules.d/60-lite-nas-systemd-control.rules"
assert_cmd "Watchdog backup covers mutable policy" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/service-watchdog.conf" \
	"path=/etc/lite-nas/service-watchdog-policy/targets.conf"
assert_cmd "privilege backup covers installed Polkit rules" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/privilege-policy.conf" \
	"path=/etc/polkit-1/rules.d"
assert_cmd "Service Metrics mounts the host system slice read-only" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-service-metrics.service" \
	'type=bind,src=/sys/fs/cgroup/system.slice,dst=/sys/fs/cgroup/system.slice,readonly'
assert_cmd "Session Manager mounts the host D-Bus socket" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-session-manager.service" \
	'type=bind,src=/run/dbus/system_bus_socket,dst=/run/dbus/system_bus_socket,readonly'
assert_cmd "Session Manager Polkit rule packaged" \
	assert_file "$packaged_config_root/polkit-1/rules.d/60-lite-nas-session-control.rules"
assert_cmd "Session Manager sudoers omitted" \
	assert_file_absent "$packaged_config_root/sudoers.d/lite-nas-session-manager"
for legacy_profile in service-watchdog services-manager system-service-monitor service-metrics session-manager mount-monitor; do
	assert_cmd "$legacy_profile host AppArmor profile omitted" \
		assert_file_absent "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.$legacy_profile"
done
assert_cmd "usb-manager config packaged" assert_file "$packaged_config_root/lite-nas/usb-manager.conf"
assert_cmd "usb-manager unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-usb-manager.service"
assert_cmd "usb-manager container profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-usb-manager-container"
assert_cmd "usb-manager follows the host USBGuard daemon lifecycle" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-usb-manager.service" \
	'BindsTo=usbguard.service'
assert_cmd "USB Manager joins the security bridge" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-usb-manager.service" \
	'--network lite-nas-security'
assert_cmd "USB Manager mounts the restricted command socket directory" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-usb-manager.service" \
	'type=bind,src=/run/lite-nas-usb-manager,dst=/run/lite-nas-usb-manager,readonly'
assert_cmd "USB Manager command helper packaged" assert_executable usr/libexec/lite-nas/usb-manager-host
assert_cmd "USB Manager command socket packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-usb-manager-command.socket"
assert_cmd "USB Manager command unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-usb-manager-command@.service"
assert_cmd "USB Manager command profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-usb-manager-command"
assert_cmd "usb-manager host identity backed up" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/usb-manager.conf" \
	'path=/etc/lite-nas/usb-manager.env'
assert_cmd "usb-manager log analysis rules packaged" \
	assert_file "$packaged_config_root/lite-nas/log-analysis/rules.d/usb-manager.json"
assert_cmd "usb-manager rsyslog tag packaged" \
	assert_file_contains "$packaged_config_root/rsyslog.d/30-lite-nas-log-analysis.conf" \
	'Tag="lite-nas-usb-manager"'
assert_cmd "usb-manager legacy sudoers omitted" \
	assert_file_absent "$packaged_config_root/sudoers.d/lite-nas-usb-manager"
assert_cmd "journal-manager backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/journal-manager.conf"
assert_cmd "before-startup script packaged" assert_file "$packaged_config_root/lite-nas/before-startup.sh"
assert_cmd "before-startup unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-before-startup.service"
assert_cmd "before-startup backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/before-startup.conf"
assert_cmd "journal-manager NATS authorization packaged" assert_file_contains "$packaged_config_root/nats-server/authorization.conf" 'user: "lite-nas-journal-manager"'
assert_cmd "journal-manager certificate rotation packaged" assert_file_contains usr/libexec/lite-nas/scripts/rotate-nats-certificates.sh 'lite-nas-journal-manager}'
# Match the packaged script's literal variable reference.
# shellcheck disable=SC2016
assert_cmd "journal-manager package deployment packaged" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'deploy.journalManager.deploy "" 0 "$PACKAGE_ROOT/journal-manager-image.tar"'
assert_cmd "journal-manager package start packaged" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'deploy.enableAndRefreshService "lite-nas-journal-manager.service"'
# Match the host manager's literal user variable reference.
# shellcheck disable=SC2016
assert_cmd "host-manager creates its NATS identity" assert_file_contains usr/libexec/lite-nas/scripts/deploy/host-manager.sh 'rotate-nats-certificates.sh" --if-missing --user "$user"'
assert_cmd "journal-manager image packaged" assert_file usr/libexec/lite-nas/journal-manager-image.tar
assert_cmd "journal-manager host binary omitted" assert_file_absent usr/libexec/lite-nas/journal-manager
assert_cmd "journal-manager host sudoers omitted" assert_file_absent "$packaged_config_root/sudoers.d/lite-nas-journal-manager"
assert_cmd "journal-manager config packaged" assert_file "$packaged_config_root/lite-nas/journal-manager.conf"
assert_cmd "journal-manager container AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-journal-manager"
assert_cmd "journal-manager journal group packaged" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-journal-manager.service" 'JOURNAL_SYSTEMD_JOURNAL_GID'
assert_cmd "journal-manager Log Analysis rules packaged" assert_file "$packaged_config_root/lite-nas/log-analysis/rules.d/journal-manager.json"
assert_cmd "host manager deploy loads AppArmor profiles" assert_file_contains usr/libexec/lite-nas/scripts/deploy/host-manager.sh 'apparmor_parser -r'
assert_cmd "users-manager binary packaged" assert_executable usr/libexec/lite-nas/users-manager
assert_cmd "docker-manager image packaged" assert_file usr/libexec/lite-nas/docker-manager-image.tar
assert_cmd "Python bytecode omitted from package" assert_no_python_cache
assert_cmd "Debian changelog uses policy filename" assert_file usr/share/doc/lite-nas/changelog.Debian.gz
assert_cmd "docker-manager UI packaged" assert_file usr/share/lite-nas/docker-manager/index.html
assert_cmd "docker-manager Nginx snippet packaged" assert_file usr/share/lite-nas/docker-manager/nginx/docker-manager.conf
assert_cmd "docker-manager unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-docker-manager.service"
assert_cmd "docker-manager AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.docker-manager-container"
assert_cmd "docker-manager backup target packaged" assert_file "$packaged_config_root/lite-nas/backup.d/docker-manager.conf"
assert_cmd "docker-manager package deployment wired" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh "deploy.dockerManager.deploy \"\" 0 \"\$PACKAGE_ROOT/docker-manager-image.tar\""
assert_cmd "docker-manager package start wired" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'deploy.enableAndRefreshService "lite-nas-docker-manager.service"'
assert_cmd "docker-manager Nginx link wired" grep -Fq '/usr/share/lite-nas/nginx/docker-manager.conf' "$package_control/postinst"
for app in backup-restore usbguard security-tasks; do
	assert_cmd "$app UI packaged" assert_file "usr/share/lite-nas/$app/index.html"
	assert_cmd "$app UI assets packaged" assert_dir "usr/share/lite-nas/$app/assets"
	assert_cmd "$app Nginx snippet packaged" assert_file "usr/share/lite-nas/$app/nginx/$app.conf"
	assert_cmd "$app Nginx link packaged" assert_symlink_target \
		"usr/share/lite-nas/nginx/$app.conf" "../$app/nginx/$app.conf"
done

assert_cmd "users-manager UI packaged" assert_file usr/share/lite-nas/users-manager/index.html
assert_cmd "users-manager Nginx snippet packaged" assert_file usr/share/lite-nas/users-manager/nginx/users-manager.conf
assert_cmd "users-manager image packaged" assert_file usr/libexec/lite-nas/users-manager-image.tar
assert_cmd "users-manager unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-users-manager.service"
assert_cmd "users-manager AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.users-manager-container"
assert_cmd "users-manager backup target packaged" assert_file "$packaged_config_root/lite-nas/backup.d/users-manager.conf"
assert_cmd "network-security image packaged" assert_file usr/libexec/lite-nas/network-security-image.tar
assert_cmd "network-security host binary omitted" assert_file_absent usr/libexec/lite-nas/network-security
assert_cmd "network-security config packaged" assert_file "$packaged_config_root/lite-nas/network-security.conf"
assert_cmd "network-security unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-network-security.service"
assert_cmd "network-security container AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-network-security"
assert_cmd "network-security container AppArmor profile backed up" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/apparmor.conf" \
	'path=/etc/apparmor.d/lite-nas-network-security'
assert_cmd "network-security legacy host AppArmor profile omitted" \
	assert_file_absent "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.network-security"
assert_cmd "network-security identity backup target packaged" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/network-security.conf" \
	'path=/etc/lite-nas/network-security.env'
assert_cmd "network-security NATS certificate backup targets packaged" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/network-security.conf" \
	'path=/etc/lite-nas/certificates/transport/lite-nas-network-security'
assert_cmd "network-security container profile selected" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-network-security.service" \
	'--security-opt=apparmor=lite-nas-network-security'
# shellcheck disable=SC2016 # The expected script contains a literal variable reference.
assert_cmd "network-security package image deployment wired" \
	assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh \
	'deploy.securityMonitor.deploy "network-security" "" 0 "$PACKAGE_ROOT/network-security-image.tar"'
assert_cmd "network-security Log Analysis source packaged" \
	assert_file "$packaged_config_root/lite-nas/log-analysis/rules.d/network-security.json"
assert_cmd "network-security file logging forwarded" \
	assert_file_contains "$packaged_config_root/rsyslog.d/30-lite-nas-log-analysis.conf" \
	'File="/var/log/lite-nas/network-security.log" Tag="lite-nas-network-security"'
# shellcheck disable=SC2016 # The expected rsyslog selector contains a literal variable reference.
assert_cmd "network-security rsyslog tag selected" \
	assert_file_contains "$packaged_config_root/rsyslog.d/30-lite-nas-log-analysis.conf" \
	'$programname == "lite-nas-network-security"'
assert_cmd "network-security rsyslog AppArmor access packaged" \
	assert_file_contains "$packaged_config_root/apparmor.d/rsyslog.d/lite-nas-log-analysis" \
	'/var/log/lite-nas/network-security.log r,'
assert_cmd "security-automation image packaged" assert_file usr/libexec/lite-nas/security-automation-image.tar
assert_cmd "security-automation effect socket packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-security-automation-effect.socket"
assert_cmd "security-automation effect profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-security-automation-effect"
assert_cmd "security-automation binary packaged" assert_executable usr/libexec/lite-nas/security-automation
assert_cmd "security-automation config packaged" assert_file "$packaged_config_root/lite-nas/security-automation.conf"
assert_cmd "security-automation rules packaged" assert_file "$packaged_config_root/lite-nas/security-automation/rules.d/authentication.json"
assert_cmd "security-automation common rules packaged" assert_file "$packaged_config_root/lite-nas/security-automation/rules.d/common.json"
assert_cmd "security-automation backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/security-automation.conf"
assert_cmd "security-automation unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-security-automation.service"
# shellcheck disable=SC2016 # The expected file content contains a literal variable reference.
assert_cmd "security-automation package deployment wired" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'deploy.securityMonitor.deploy "security-automation" "$PACKAGE_ROOT/security-automation" 0 "$PACKAGE_ROOT/security-automation-image.tar"'
assert_cmd "security-automation package start wired" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'deploy.enableAndRefreshService "lite-nas-security-automation.service"'
assert_cmd "security-automation CLI config packaged" assert_file "$packaged_config_root/lite-nas/security-automation-cli.conf"
assert_cmd "security-automation CLI binary packaged" assert_executable usr/libexec/lite-nas/security-automation-cli
assert_cmd "security-automation CLI command linked" assert_symlink_target usr/bin/security-automation-cli /usr/libexec/lite-nas/security-automation-cli
# shellcheck disable=SC2016 # The expected file content contains a literal variable reference.
assert_cmd "security-automation CLI package deployment wired" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'deploy.securityAutomationCLI.deploy "$PACKAGE_ROOT/security-automation-cli"'
assert_cmd "security-automation CLI backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/security-automation-cli.conf"
assert_cmd "network-security backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/network-security.conf"
assert_cmd "network-security unit requires AppArmor" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-network-security.service" 'AssertSecurity=apparmor'
assert_cmd "system-logging-manager-cli binary packaged" assert_executable usr/libexec/lite-nas/system-logging-manager-cli
assert_cmd "security-logging-manager-cli binary packaged" assert_executable usr/libexec/lite-nas/security-logging-manager-cli
assert_cmd "system-metrics-cli binary packaged" assert_executable usr/libexec/lite-nas/system-metrics-cli
assert_cmd "network-metrics-cli binary packaged" assert_executable usr/libexec/lite-nas/network-metrics-cli
assert_cmd "zfs-metrics-cli binary packaged" assert_executable usr/libexec/lite-nas/zfs-metrics-cli
assert_cmd "ZFS Metrics container image archive packaged" assert_file usr/libexec/lite-nas/zfs-metrics-image.tar
assert_cmd "ZFS Metrics host executable is not packaged" assert_file_absent usr/libexec/lite-nas/zfs-metrics
assert_cmd "ZFS Metrics image is loaded during package deployment" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'zfs-metrics-image.tar'
assert_cmd "ZFS Metrics deploy builds the shared ZFS stage" assert_file_contains usr/libexec/lite-nas/scripts/deploy/zfs-metrics.sh 'docker/lite-nas-zfs/Dockerfile'
assert_cmd "File Service image archive packaged" assert_file usr/libexec/lite-nas/file-service-image.tar
assert_cmd "File Service host executable omitted" assert_file_absent usr/libexec/lite-nas/file-service
assert_cmd "File Writer host executable omitted" assert_file_absent usr/libexec/lite-nas/lite-nas-file-writer
assert_cmd "Stream Service image archive packaged" assert_file usr/libexec/lite-nas/stream-service-image.tar
assert_cmd "Stream Service host executable omitted" assert_file_absent usr/libexec/lite-nas/stream-service
assert_cmd "web-gateway image packaged" assert_file usr/libexec/lite-nas/web-gateway-image.tar
assert_cmd "web-gateway host binary omitted" assert_file_absent usr/libexec/lite-nas/web-gateway
assert_cmd "web-gateway unit selects its AppArmor profile" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-web-gateway.service" 'apparmor=lite-nas-web-gateway'
assert_cmd "web-gateway identity backup target packaged" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/web-gateway.conf" 'path=/etc/lite-nas/web-gateway.env'
assert_cmd "Moments service image archive packaged" assert_file usr/libexec/lite-nas/moments-model-images.tar.zst
assert_cmd "legacy Moments host binary absent" assert_file_absent usr/libexec/lite-nas/moments
assert_cmd "Moments API image tag packaged" assert_file usr/libexec/lite-nas/moments-image-tag
assert_cmd "Moments media processor image tag packaged" assert_file usr/libexec/lite-nas/moments-media-processor-image-tag
assert_cmd "Moments captions image tag packaged" assert_file usr/libexec/lite-nas/moments-captions-image-tag
assert_cmd "Moments vectors image tag packaged" assert_file usr/libexec/lite-nas/moments-vectors-image-tag
assert_cmd "Moments translate image tag packaged" assert_file usr/libexec/lite-nas/moments-translate-image-tag
assert_cmd "backup-restore image packaged" assert_file usr/libexec/lite-nas/backup-restore-image.tar
assert_cmd "backup-restore host executable omitted" assert_file_absent usr/libexec/lite-nas/backup-restore
assert_cmd "backup-restore identity backup target packaged" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/backup-restore.conf" 'path=/etc/lite-nas/backup-restore.env'
assert_cmd "backup-restore CLI packaged" assert_executable usr/libexec/lite-nas/backup-restore-cli
assert_cmd "backup-restore CLI command linked" assert_symlink_target usr/bin/backup-restore-cli /usr/libexec/lite-nas/backup-restore-cli
assert_cmd "backup-restore service unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-backup-restore.service"
assert_cmd "Backup and Restore NATS relay unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-backup-nats.service"
assert_cmd "Backup and Restore NATS relay profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-backup-nats"
for backup_input in /etc/lite-nas/backup-restore.conf /etc/lite-nas/backup.d; do
	assert_cmd "backup-restore mounts $backup_input read-only" \
		assert_file_contains "$packaged_config_root/systemd/system/lite-nas-backup-restore.service" \
		"src=$backup_input,dst=$backup_input,readonly"
done
assert_cmd "backup-restore unit uses deployment UID and GID" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-backup-restore.service" \
	"--user=\${BACKUP_RESTORE_UID}:\${BACKUP_RESTORE_GID}"
assert_cmd "backup-restore service profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-backup-restore-container"
assert_cmd "backup-restore CLI profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.backup-restore-cli"
assert_cmd "Moments frontend packaged" assert_file usr/libexec/lite-nas/moments-assets/index.html
assert_cmd "Moments offline city data packaged" assert_file usr/share/lite-nas/moments/cities1000.zip
assert_cmd "Moments city data attribution packaged" assert_file usr/share/lite-nas/moments/GEONAMES-ATTRIBUTION.md
assert_cmd "package runtime deploy entrypoint packaged" assert_executable usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh
assert_cmd "containerized Go service deploy helper packaged" assert_file usr/libexec/lite-nas/scripts/deploy/containerized-go-service.sh
assert_cmd "file-service deploy helper packaged" assert_file usr/libexec/lite-nas/scripts/deploy/file-service.sh
assert_cmd "stream-service deploy helper packaged" assert_file usr/libexec/lite-nas/scripts/deploy/stream-service.sh
assert_cmd "stream-service sudoers packaged" assert_file "$packaged_config_root/sudoers.d/lite-nas-stream-service-read"
assert_cmd "stream-service preview helper is permitted" assert_file_contains "$packaged_config_root/sudoers.d/lite-nas-stream-service-read" '--preview-file *'
assert_cmd "file-service deploy provisions read ACLs" assert_file_contains usr/libexec/lite-nas/scripts/deploy/file-service.sh 'deploy.fileService.provisionReadACL'
assert_cmd "file-service deploy rotates its NATS certificate" assert_file_contains usr/libexec/lite-nas/scripts/deploy/file-service.sh 'rotate-nats-certificates.sh'
assert_cmd "deploy configs entrypoint packaged" assert_executable usr/libexec/lite-nas/scripts/deploy-configs.sh
assert_cmd "optional Docker installer packaged" assert_executable usr/libexec/lite-nas/scripts/deploy/optional-container.sh
assert_cmd "package runtime deploys configured tunnels" \
	assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'deploy.liteNAS.deployOptionalTunnels'
assert_cmd "Retired NATS host bridge definition omitted" \
	assert_file_absent "$packaged_config_root/lite-nas/docker-networks/nats-host.args"
assert_cmd "Restricted NATS bridge firewall packaged" \
	assert_file "$packaged_config_root/lite-nas/docker-networks/nats-restricted.nft"
for managed_network in nats cloudflared tailscale; do
	assert_cmd "$managed_network Docker network definition packaged" \
		assert_file "$packaged_config_root/lite-nas/docker-networks/$managed_network.args"
	assert_cmd "$managed_network Docker network definition backed up" \
		assert_file_contains "$packaged_config_root/lite-nas/backup.d/docker-runtime.conf" \
		"path=/etc/lite-nas/docker-networks/$managed_network.args"
done
optional_container_root=usr/libexec/lite-nas/configs/optional-containers
assert_cmd "PostgreSQL installer packaged" assert_executable usr/libexec/lite-nas/scripts/deploy/postgresql-container.sh
assert_cmd "PostgreSQL image archive packaged" assert_file usr/libexec/lite-nas/postgresql-image.tar
assert_cmd "PostgreSQL opt-in unit packaged" assert_file "$optional_container_root/postgresql/systemd/postgresql-docker.service"
assert_cmd "PostgreSQL resource slice packaged" assert_file "$optional_container_root/postgresql/systemd/system-lite_nas_postgresql.slice"
for script in update.sh network.sh run-logged.sh cloudflared/wait-online.sh tailscale/wait-daemon.sh; do
	assert_cmd "optional Docker $script executable" assert_executable "$optional_container_root/$script"
done
for service in cloudflared tailscale; do
	assert_cmd "$service image archive packaged" assert_file "usr/libexec/lite-nas/$service-image.tar"
	assert_cmd "$service updater unit available for opt-in deployment" assert_file "$optional_container_root/$service/systemd/$service-update.service"
	assert_cmd "$service updater omitted from default deployment" assert_file_absent "usr/libexec/lite-nas/configs/etc/systemd/system/$service-update.service"
done
assert_cmd "Cloudflare profile permits the legacy PATH-resolved executable" \
	assert_file_contains "$optional_container_root/cloudflared/apparmor/cloudflared-docker" \
	"/usr/bin/cloudflared rixm,"
assert_cmd "Cloudflare profile permits the packaged executable" \
	assert_file_contains "$optional_container_root/cloudflared/apparmor/cloudflared-docker" \
	"/usr/local/bin/cloudflared rixm,"
assert_cmd "service-admin kill helper packaged" assert_executable usr/libexec/lite-nas/scripts/helpers/lite-nas-kill-pid.sh
assert_cmd "deploy configs installs service-admin kill helper" assert_file_contains usr/libexec/lite-nas/scripts/deploy-configs.sh "kill_helper_target=\"\${LITE_NAS_KILL_HELPER_TARGET:-/usr/libexec/lite-nas/lite-nas-kill-pid}\""
assert_cmd "package deploy applies configs with NATS preservation option" assert_file_contains usr/libexec/lite-nas/scripts/deploy/lite-nas.sh "\"\$LITE_NAS_REPO_ROOT/scripts/deploy-configs.sh\" \"\${config_deploy_args[@]}\""
# shellcheck disable=SC2016 # Match literal variable references in packaged scripts.
assert_cmd "package postinstall deploys File Service image" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'deploy.fileService.deploy "" 0 "$PACKAGE_ROOT/file-service-image.tar"'
# shellcheck disable=SC2016 # Match literal variable references in packaged scripts.
assert_cmd "package postinstall deploys Stream Service image" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'deploy.streamService.deploy "" 0 "$PACKAGE_ROOT/stream-service-image.tar"'
# shellcheck disable=SC2016 # Match literal variable references in the deployment helper.
assert_cmd "File Service image contains writer build input" assert_file_contains usr/libexec/lite-nas/scripts/deploy/file-service.sh 'file-service "$image_archive" "$writer_binary"'
assert_cmd "File Service Log Analysis drop-in packaged" assert_file "$packaged_config_root/lite-nas/log-analysis/rules.d/file-service.json"
assert_cmd "Stream Service Log Analysis drop-in packaged" assert_file "$packaged_config_root/lite-nas/log-analysis/rules.d/stream-service.json"
assert_cmd "File Service rsyslog tag packaged" assert_file_contains "$packaged_config_root/rsyslog.d/30-lite-nas-log-analysis.conf" 'Tag="lite-nas-file-service"'
assert_cmd "Stream Service rsyslog tag packaged" assert_file_contains "$packaged_config_root/rsyslog.d/30-lite-nas-log-analysis.conf" 'Tag="lite-nas-stream-service"'
assert_cmd "File Service logs readable by rsyslog" assert_file_contains "$packaged_config_root/apparmor.d/rsyslog.d/lite-nas-log-analysis" '/var/log/lite-nas/file-service.log r,'
assert_cmd "Stream Service logs readable by rsyslog" assert_file_contains "$packaged_config_root/apparmor.d/rsyslog.d/lite-nas-log-analysis" '/var/log/lite-nas/stream-service.log r,'
assert_cmd "NATS preservation skips only NATS config entries" assert_file_contains usr/libexec/lite-nas/scripts/deploy-configs.sh "[ \"\$config_name\" = \"nats-server.conf\" ]"
assert_cmd "resources-monitor deploy script packaged" assert_executable usr/libexec/lite-nas/scripts/deploy/resources-monitor.sh
assert_cmd "etc permission normalizer packaged" assert_executable usr/libexec/lite-nas/scripts/deploy/normalize-etc-permissions.sh
assert_cmd "package version config packaged" assert_file usr/libexec/lite-nas/scripts/config/version.conf

assert_cmd "system-logging-manager-cli symlink packaged" assert_symlink_target usr/bin/system-logging-manager-cli /usr/libexec/lite-nas/system-logging-manager-cli
assert_cmd "security-logging-manager-cli symlink packaged" assert_symlink_target usr/bin/security-logging-manager-cli /usr/libexec/lite-nas/security-logging-manager-cli
assert_cmd "system-metrics-cli symlink packaged" assert_symlink_target usr/bin/system-metrics-cli /usr/libexec/lite-nas/system-metrics-cli
assert_cmd "network-metrics-cli symlink packaged" assert_symlink_target usr/bin/network-metrics-cli /usr/libexec/lite-nas/network-metrics-cli
assert_cmd "zfs-metrics-cli symlink packaged" assert_symlink_target usr/bin/zfs-metrics-cli /usr/libexec/lite-nas/zfs-metrics-cli
assert_cmd "File Writer host command omitted" assert_file_absent usr/bin/lite-nas-file-writer

assert_cmd "packaged lite-nas config directory exists" assert_dir "$packaged_config_root/lite-nas"
assert_cmd "lite-nas backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/lite-nas.conf"
assert_cmd "logrotate backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/logrotate.conf"
assert_cmd "PAM backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/pam.conf"
assert_cmd "auditd backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/auditd.conf"
assert_cmd "SSH backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/ssh.conf"
assert_cmd "journald backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/journald.conf"
assert_cmd "journald retention drop-in packaged" assert_file "$packaged_config_root/systemd/journald.conf.d/30-lite-nas-retention.conf"
assert_cmd "journal vacuum service packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-journal-vacuum.service"
assert_cmd "journal vacuum timer packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-journal-vacuum.timer"
assert_cmd "logrotate policy keeps seven days" assert_file_contains "$packaged_config_root/logrotate.d/lite-nas" 'maxage 7'
assert_cmd "GRUB backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/grub.conf"
assert_cmd "nginx backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/nginx.conf"
assert_cmd "privilege policy backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/privilege-policy.conf"
assert_cmd "kernel hardening backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/kernel-hardening.conf"
assert_cmd "storage recovery backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/storage-recovery.conf"
assert_cmd "time sync backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/time-sync.conf"
assert_cmd "package trust backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/package-trust.conf"
assert_cmd "Netplan backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/netplan.conf"
assert_cmd "USBGuard backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/usbguard.conf"
assert_cmd "UFW rule backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/ufw-rules.conf"
assert_cmd "Cloudflare tunnel file backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/cloudflared.conf"
assert_cmd "deprecated Tailscale preference backup spec absent" assert_file_absent "$packaged_config_root/lite-nas/backup.d/tailscale.conf"
assert_cmd "auth.conf packaged" assert_file "$packaged_config_root/lite-nas/auth.conf"
assert_cmd "rbac-service.conf packaged" assert_file "$packaged_config_root/lite-nas/rbac-service.conf"
assert_cmd "system-logging-manager.conf packaged" assert_file "$packaged_config_root/lite-nas/system-logging-manager.conf"
assert_cmd "security-logging-manager.conf packaged" assert_file "$packaged_config_root/lite-nas/security-logging-manager.conf"
assert_cmd "system-metrics.conf packaged" assert_file "$packaged_config_root/lite-nas/system-metrics.conf"
assert_cmd "zfs-metrics.conf packaged" assert_file "$packaged_config_root/lite-nas/zfs-metrics.conf"
assert_cmd "system-logging-manager-cli.conf packaged" assert_file "$packaged_config_root/lite-nas/system-logging-manager-cli.conf"
assert_cmd "security-logging-manager-cli.conf packaged" assert_file "$packaged_config_root/lite-nas/security-logging-manager-cli.conf"
assert_cmd "system-email-notifier.conf packaged" assert_file "$packaged_config_root/lite-nas/system-email-notifier.conf"
assert_cmd "security-email-notifier.conf packaged" assert_file "$packaged_config_root/lite-nas/security-email-notifier.conf"
assert_cmd "network-metrics.conf packaged" assert_file "$packaged_config_root/lite-nas/network-metrics.conf"
assert_cmd "process-metrics.conf packaged" assert_file "$packaged_config_root/lite-nas/process-metrics.conf"
assert_cmd "disk-metrics.conf packaged" assert_file "$packaged_config_root/lite-nas/disk-metrics.conf"
assert_cmd "service-metrics.conf packaged" assert_file "$packaged_config_root/lite-nas/service-metrics.conf"
assert_cmd "network-metrics-cli.conf packaged" assert_file "$packaged_config_root/lite-nas/network-metrics-cli.conf"
assert_cmd "resources-monitor.conf packaged" assert_file "$packaged_config_root/lite-nas/resources-monitor.conf"
assert_cmd "litenas-integrity.conf packaged" assert_file "$packaged_config_root/lite-nas/litenas-integrity.conf"
assert_cmd "litenas-integrity host identity backed up" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/litenas-integrity.conf" \
	'path=/etc/lite-nas/litenas-integrity.env'
assert_cmd "litenas-integrity defaults to mounted host root" \
	assert_file_contains "$packaged_config_root/lite-nas/litenas-integrity.conf" \
	'host_prefix=/mnt/host'
assert_cmd "litenas-integrity log analysis rules packaged" \
	assert_file "$packaged_config_root/lite-nas/log-analysis/rules.d/litenas-integrity.json"
assert_cmd "AIDE backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/aide.conf"
assert_cmd "AIDE LiteNAS rule groups packaged" assert_file "$packaged_config_root/aide/aide.conf.d/00_litenas_integrity_groups"
assert_cmd "AIDE home exclusion packaged" assert_file "$packaged_config_root/aide/aide.conf.d/01_litenas_exclude_home"
assert_cmd "AIDE log exclusion packaged" assert_file "$packaged_config_root/aide/aide.conf.d/02_litenas_exclude_logs"
assert_cmd "AIDE ZFS mount exclusion packaged" assert_file "$packaged_config_root/aide/aide.conf.d/03_litenas_exclude_zfs_tank"
assert_cmd "AIDE temporary directory exclusions packaged" assert_file "$packaged_config_root/aide/aide.conf.d/04_litenas_exclude_temporary"
assert_cmd "AIDE virtual filesystem exclusions packaged" assert_file "$packaged_config_root/aide/aide.conf.d/05_litenas_exclude_virtual"
assert_cmd "AIDE mutable state exclusions packaged" assert_file "$packaged_config_root/aide/aide.conf.d/06_litenas_exclude_mutable_state"
assert_cmd "AIDE Docker runtime exclusions packaged" assert_file "$packaged_config_root/aide/aide.conf.d/07_litenas_exclude_docker_runtime"
assert_cmd "AIDE etc rules packaged" assert_file "$packaged_config_root/aide/aide.conf.d/80_litenas_etc"
assert_cmd "AIDE executable rules packaged" assert_file "$packaged_config_root/aide/aide.conf.d/81_litenas_bin"
assert_cmd "AIDE library rules packaged" assert_file "$packaged_config_root/aide/aide.conf.d/82_litenas_lib"
assert_cmd "AIDE libexec rules packaged" assert_file "$packaged_config_root/aide/aide.conf.d/83_litenas_litenas_binaries"
assert_cmd "AIDE boot rules packaged" assert_file "$packaged_config_root/aide/aide.conf.d/85_litenas_boot"
assert_cmd "AIDE Docker image rules packaged" assert_file "$packaged_config_root/aide/aide.conf.d/86_litenas_docker_images"
assert_cmd "AIDE Docker image rule generator packaged" assert_file "usr/libexec/lite-nas/scripts/deploy/refresh-docker-aide-rules.py"
assert_cmd "AIDE LiteNAS state exclusion packaged" assert_file "$packaged_config_root/aide/aide.conf.d/84_litenas_var_lib"
assert_cmd "zfs-metrics-cli.conf packaged" assert_file "$packaged_config_root/lite-nas/zfs-metrics-cli.conf"
assert_cmd "system metrics rule packaged" assert_file "$packaged_config_root/lite-nas/resources-monitor/rules/system-metrics.json"
assert_cmd "common metrics rule file packaged" assert_file "$packaged_config_root/lite-nas/resources-monitor/rules/common.json"
assert_cmd "network metrics rule packaged" assert_file "$packaged_config_root/lite-nas/resources-monitor/rules/network-metrics.json"
assert_cmd "disk metrics rule packaged" assert_file "$packaged_config_root/lite-nas/resources-monitor/rules/disk-metrics.json"
assert_cmd "zfs metrics rule packaged" assert_file "$packaged_config_root/lite-nas/resources-monitor/rules/zfs-metrics.json"
assert_cmd "service metrics rule packaged" assert_file "$packaged_config_root/lite-nas/resources-monitor/rules/service-metrics.json"
assert_cmd "sensor monitor rule packaged" assert_file "$packaged_config_root/lite-nas/resources-monitor/rules/sensor-monitor.json"
assert_cmd "sensor monitor image packaged" assert_file usr/libexec/lite-nas/sensor-monitor-image.tar
assert_cmd "sensor monitor host binary omitted" assert_file_absent usr/libexec/lite-nas/sensor-monitor
assert_cmd "sensor monitor config packaged" assert_file "$packaged_config_root/lite-nas/sensor-monitor.conf"
assert_cmd "sensor monitor uses dedicated NATS certificate" assert_file_contains "$packaged_config_root/lite-nas/sensor-monitor.conf" 'lite-nas-sensor-monitor/client.crt'
assert_cmd "sensor names packaged" assert_file "$packaged_config_root/lite-nas/sensor-names.json"
assert_cmd "sensor monitor unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-sensor-monitor.service"
assert_cmd "sensor monitor AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.sensor-monitor"
assert_cmd "sensor monitor vcio udev rule packaged" assert_file "$packaged_config_root/udev/rules.d/99-lite-nas-vcio.rules"
assert_cmd "sensor monitor NATS identity authorized" assert_file_contains "$packaged_config_root/nats-server/authorization.conf" 'user: "lite-nas-sensor-monitor"'
assert_cmd "sensor monitor package deployment wired" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh "deploy.sensorMonitor.deploy \"\" 0 \"\$PACKAGE_ROOT/sensor-monitor-image.tar\""
assert_cmd "sensor monitor package start wired" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'deploy.sensorMonitor.enableAndStart'
assert_cmd "sensor monitor dynamic device launcher packaged" assert_executable usr/libexec/lite-nas/sensor-monitor-container
assert_cmd "sensor monitor NATS certificate creation wired" assert_file_contains usr/libexec/lite-nas/scripts/deploy/sensor-monitor.sh 'rotate-nats-certificates.sh'
assert_cmd "sensor monitor backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/sensor-monitor.conf"
assert_cmd "operational safety config packaged" assert_file "$packaged_config_root/lite-nas/operational-safety-automation.conf"
assert_cmd "operational-safety-automation image packaged" assert_file usr/libexec/lite-nas/operational-safety-automation-image.tar
assert_cmd "operational-safety-automation effect socket packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-operational-safety-automation-effect.socket"
assert_cmd "operational-safety-automation effect profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-operational-safety-automation-effect"
assert_cmd "operational safety binary packaged" assert_executable usr/libexec/lite-nas/operational-safety-automation
assert_cmd "operational safety rule skeleton packaged" assert_file "$packaged_config_root/lite-nas/operational-safety-automation/rules.d/common.json"
assert_cmd "operational safety backup spec packaged" assert_file "$packaged_config_root/lite-nas/backup.d/operational-safety-automation.conf"
assert_cmd "operational safety unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-operational-safety-automation.service"
assert_cmd "operational safety AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-operational-safety-automation"
assert_cmd "operational safety package deployment wired" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh "deploy.securityMonitor.deploy \"operational-safety-automation\" \"\$PACKAGE_ROOT/operational-safety-automation\" 0 \"\$PACKAGE_ROOT/operational-safety-automation-image.tar\""
assert_cmd "operational safety package start wired" assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh 'deploy.enableAndRefreshService "lite-nas-operational-safety-automation.service"'
assert_cmd "web-gateway.conf packaged" assert_file "$packaged_config_root/lite-nas/web-gateway.conf"
assert_cmd "moments.conf packaged" assert_file "$packaged_config_root/lite-nas/moments.conf"
assert_cmd "Moments Nginx host packaged" assert_file "$packaged_config_root/nginx/sites-available/lite-nas-moments.conf"
assert_cmd "Moments embedded Nginx mount packaged" assert_file "$packaged_config_root/nginx/snippets/lite-nas-moments-embedded.conf"
assert_cmd "admin Nginx site includes Moments mount" assert_file_contains "$packaged_config_root/nginx/sites-available/lite-nas-web-gateway.conf" 'include /etc/nginx/snippets/lite-nas-moments-embedded.conf;'
assert_cmd "legacy Moments host AppArmor profile absent" assert_file_absent "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.moments"
assert_cmd "Moments API container profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.moments-api-container"
assert_cmd "Moments media processor container profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.moments-media-processor-container"
assert_cmd "Moments translate AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.moments-translate-container"
assert_cmd "Moments unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-moments.service"
assert_cmd "Moments media processor unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-moments-media-processor.service"
assert_cmd "Moments media processor requires AppArmor" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-moments-media-processor.service" 'AssertSecurity=apparmor'
assert_cmd "Moments media processor config packaged" assert_file "$packaged_config_root/lite-nas/moments-media-processor.conf"
assert_cmd "Moments API runs as its dedicated host account in Docker" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-moments.service" "--user=\${MODEL_USER_ID}:\${MODEL_GROUP_ID}"
assert_cmd "Moments processor uses host service IDs" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-moments-media-processor.service" "--user=\${MODEL_USER_ID}:\${MODEL_GROUP_ID}"
assert_cmd "Moments API drops container capabilities" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-moments.service" '--cap-drop=ALL'
assert_cmd "Moments processor drops container capabilities" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-moments-media-processor.service" '--cap-drop=ALL'
assert_cmd "Moments processor systemd launcher has no capabilities" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-moments-media-processor.service" 'CapabilityBoundingSet='
assert_cmd "Moments processor systemd launcher only uses local sockets" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-moments-media-processor.service" 'RestrictAddressFamilies=AF_UNIX'
assert_cmd "Moments processor systemd launcher has no network access" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-moments-media-processor.service" 'IPAddressDeny=any'
assert_cmd "Moments caption service unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-moments-captions.service"
assert_cmd "Moments vector service unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-moments-vectors.service"
assert_cmd "Moments translate service unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-moments-translate.service"
for model_service in captions vectors translate; do
	assert_cmd "Moments $model_service model limited to one CPU" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-moments-$model_service.service" '--cpus=1.0'
done
assert_cmd "file-service.conf packaged" assert_file "$packaged_config_root/lite-nas/file-service.conf"
assert_cmd "stream-service.conf packaged" assert_file "$packaged_config_root/lite-nas/stream-service.conf"
assert_cmd "stream-service uses dedicated NATS certificate" assert_file_contains "$packaged_config_root/lite-nas/stream-service.conf" 'lite-nas-stream-service/client.crt'
assert_cmd "stream-service listens on the HTTP bridge" assert_file_contains "$packaged_config_root/lite-nas/stream-service.conf" 'address=172.30.83.6:8083'
assert_cmd "stream-service NATS identity is authorized" assert_file_contains "$packaged_config_root/nats-server/authorization.conf" 'user: "lite-nas-stream-service"'
assert_cmd "password-change start RPC authorized" assert_file_contains "$packaged_config_root/nats-server/authorization.conf" '"auth.rpc.password_change.start"'
assert_cmd "password-change reply RPC authorized" assert_file_contains "$packaged_config_root/nats-server/authorization.conf" '"auth.rpc.password_change.reply"'

assert_cmd "resources-monitor unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-resources-monitor.service"
assert_cmd "system logging manager unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-system-logging-manager.service"
assert_cmd "security logging manager unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-security-logging-manager.service"
assert_cmd "system email notifier unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-system-email-notifier.service"
assert_cmd "security email notifier unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-security-email-notifier.service"
assert_cmd "rbac unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-rbac.service"
assert_cmd "rbac unit joins storage read group" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-rbac.service" \
	"--group-add=\${RBAC_LITE_NAS_FS_RD_GID}"
assert_cmd "rbac container uses a read-only host root with live mount propagation" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-rbac.service" \
	'readonly,bind-propagation=rslave'
assert_cmd "rbac avoids incompatible recursive read-only propagation" \
	assert_file_lacks "$packaged_config_root/systemd/system/lite-nas-rbac.service" \
	'bind-recursive=readonly'
assert_cmd "rbac container uses its constrained sudo AppArmor profile" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-rbac.service" \
	'apparmor=lite-nas-rbac-service'
assert_cmd "rbac sudo child receives setuid capability" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-rbac.service" \
	'--cap-add=SETUID'
assert_cmd "rbac sudo child receives setgid capability" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-rbac.service" \
	'--cap-add=SETGID'
assert_cmd "rbac sudo child can write sudo audit records" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-rbac.service" \
	'--cap-add=AUDIT_WRITE'
assert_cmd "rbac container policy source packaged" \
	assert_file "$packaged_config_root/lite-nas/log-analysis/rules.d/rbac-service.json"
assert_cmd "network-metrics unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-network-metrics.service"
assert_cmd "network metrics mounts host namespace counters read-only" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-network-metrics.service" \
	'src=/proc/1/net,dst=/mnt/host/proc/net,readonly'
assert_cmd "disk-metrics unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-disk-metrics.service"
assert_cmd "disk metrics container mounts a read-only host root with live mount propagation" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-disk-metrics.service" \
	'readonly,bind-propagation=rslave'
assert_cmd "disk metrics avoids incompatible recursive read-only propagation" \
	assert_file_lacks "$packaged_config_root/systemd/system/lite-nas-disk-metrics.service" \
	'bind-recursive=readonly'
assert_cmd "sensor monitor container mounts a read-only host root with live mount propagation" \
	assert_file_contains "$package_root/usr/libexec/lite-nas/sensor-monitor-container" \
	'readonly,bind-propagation=rslave'
assert_cmd "sensor monitor avoids incompatible recursive read-only propagation" \
	assert_file_lacks "$package_root/usr/libexec/lite-nas/sensor-monitor-container" \
	'bind-recursive=readonly'
assert_cmd "service-metrics unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-service-metrics.service"
assert_cmd "process-metrics unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-process-metrics.service"
assert_cmd "zfs-metrics unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-zfs-metrics.service"
assert_cmd "litenas-integrity unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-integrity.service"
assert_cmd "litenas-integrity unit runs its container profile" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-integrity.service" \
	'--security-opt=apparmor=lite-nas-litenas-integrity-container'
assert_cmd "litenas-integrity mounts host root read-only" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-integrity.service" \
	'--volume /:/mnt/host:ro,rslave'
assert_cmd "file-service unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-file-service.service"
assert_cmd "stream-service unit template packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-stream-service.service"
# shellcheck disable=SC2016 # Match literal systemd environment-variable references.
assert_cmd "file-service unit uses generated host identity" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-file-service.service" '--user=${FILE_SERVICE_UID}:${FILE_SERVICE_GID}'
# shellcheck disable=SC2016 # Match literal systemd environment-variable references.
assert_cmd "stream-service unit uses generated host identity" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-stream-service.service" '--user=${STREAM_SERVICE_UID}:${STREAM_SERVICE_GID}'
assert_cmd "file-service identity environment backed up" assert_file_contains "$packaged_config_root/lite-nas/backup.d/file-service.conf" 'path=/etc/lite-nas/file-service.env'
assert_cmd "file-service upload metadata backed up" assert_file_contains "$packaged_config_root/lite-nas/backup.d/file-service.conf" 'path=/var/lib/lite-nas/file-service/uploads'
assert_cmd "stream-service identity environment backed up" assert_file_contains "$packaged_config_root/lite-nas/backup.d/stream-service.conf" 'path=/etc/lite-nas/stream-service.env'
assert_cmd "file-service container user namespace is host" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-file-service.service" '--userns host'
assert_cmd "stream-service container user namespace is host" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-stream-service.service" '--userns host'
assert_cmd "file-service host root is writable for service operations" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-file-service.service" 'src=/,dst=/mnt/host,bind-propagation=rslave'
assert_cmd "stream-service host root is read-only with live mount propagation" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-stream-service.service" \
	'src=/,dst=/mnt/host,readonly,bind-propagation=rslave'
assert_cmd "stream-service avoids incompatible recursive read-only propagation" \
	assert_file_lacks "$packaged_config_root/systemd/system/lite-nas-stream-service.service" \
	'bind-recursive=readonly'
assert_cmd "stream-service preview uses bounded private tmpfs" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-stream-service.service" '--tmpfs /tmp:rw,noexec,nosuid,nodev,size=64m,mode=1777'

assert_cmd "postfix main.cf template packaged" assert_file "$packaged_config_root/postfix/main.cf"
assert_cmd "postfix master.cf template packaged" assert_file "$packaged_config_root/postfix/master.cf"
assert_cmd "postfix container AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.postfix-container"
assert_cmd "NATS container AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.nats-container"
assert_cmd "obsolete auth host AppArmor profile omitted" assert_file_absent "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.auth-service"
assert_cmd "package bootstrap reloads AppArmor profiles" assert_file_contains usr/libexec/lite-nas/scripts/deploy/lite-nas.sh 'deploy.apparmor.deploy 1'
assert_cmd "rbac AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.rbac-service"
assert_cmd "system-metrics AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.system-metrics"
assert_cmd "zfs-metrics AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.zfs-metrics"
assert_cmd "resources-monitor AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.resources-monitor-container"
assert_cmd "litenas-integrity container AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-litenas-integrity-container"
assert_cmd "Integrity container profile can execute its service binary" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-litenas-integrity-container" \
	'/usr/libexec/lite-nas/litenas-integrity ix'
assert_cmd "Integrity container profile can execute the sudo target" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-litenas-integrity-container" \
	'/usr/bin/sudo.ws ix'
assert_cmd "Integrity container profile can execute systemd-id128 for AIDE config fragments" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-litenas-integrity-container" \
	'/usr/bin/systemd-id128 ix'
assert_cmd "Integrity container profile can read the boot ID for AIDE config fragments" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-litenas-integrity-container" \
	'/proc/sys/kernel/random/boot_id r'
assert_cmd "Integrity container profile can recursively read system configuration" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-litenas-integrity-container" \
	'/etc/** r'
assert_cmd "Integrity container profile can recursively read host package metadata" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-litenas-integrity-container" \
	'/var/lib/dpkg/** r'
assert_cmd "Integrity container profile can recursively read host scan paths" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-litenas-integrity-container" \
	'/mnt/host/** r'
assert_cmd "Integrity container profile can write AIDE database files" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-litenas-integrity-container" \
	'/var/lib/aide/** rwk'
assert_cmd "Integrity container profile can execute standard system commands under confinement" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-litenas-integrity-container" \
	'/usr/bin/** ix'
assert_cmd "Integrity container profile can execute trusted AIDE config fragments" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-litenas-integrity-container" \
	'/etc/aide/aide.conf.d/* ix'
assert_cmd "Integrity container profile permits standard utility directories under confinement" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-litenas-integrity-container" \
	'/usr/lib/cargo/bin/coreutils/** ix'
assert_cmd "Integrity unit sets a resolvable host name for host configuration fragments" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-integrity.service" \
	'--hostname=%H'
assert_cmd "Integrity unit excludes live Docker submounts" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-integrity.service" \
	'type=bind,src=/var/lib/docker,dst=/mnt/host/var/lib/docker,readonly,bind-recursive=disabled'
assert_cmd "Integrity unit mounts the host machine ID read-only" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-integrity.service" \
	'--volume /etc/machine-id:/etc/machine-id:ro'
assert_cmd "Integrity unit mounts host dpkg configuration read-only" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-integrity.service" \
	'--volume /etc/dpkg:/etc/dpkg:ro'
assert_cmd "Integrity unit mounts host dpkg metadata read-only" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-integrity.service" \
	'--volume /var/lib/dpkg:/var/lib/dpkg:ro'
assert_cmd "Integrity unit mounts host AIDE configuration read-only" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-integrity.service" \
	'--volume /etc/aide:/etc/aide:ro'
assert_cmd "Integrity unit mounts host AIDE database read-write" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-integrity.service" \
	'--volume /var/lib/aide:/var/lib/aide:rw'
assert_cmd "USB Manager container AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-usb-manager-container"
assert_cmd "USB Manager container profile can execute its service binary" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-usb-manager-container" \
	'/usr/libexec/lite-nas/usb-manager ix'
assert_cmd "USB Manager container profile can execute the sudo target" \
	assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-usb-manager-container" \
	'/usr/bin/sudo.ws ix'
assert_cmd "USB Manager container AppArmor profile backed up" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/apparmor.conf" \
	'path=/etc/apparmor.d/lite-nas-usb-manager-container'
assert_cmd "Integrity container AppArmor profile backed up" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/apparmor.conf" \
	'path=/etc/apparmor.d/lite-nas-litenas-integrity-container'
assert_cmd "USB Manager legacy host profile omitted" \
	assert_file_absent "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.usb-manager"
assert_cmd "Integrity legacy host profile omitted" \
	assert_file_absent "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.litenas-integrity"
assert_cmd "system-logging-manager AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.system-logging-manager"
assert_cmd "security-logging-manager AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.security-logging-manager"
assert_cmd "system-email-notifier AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.system-email-notifier"
assert_cmd "security-email-notifier AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.security-email-notifier"
assert_cmd "network-metrics AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.network-metrics"
assert_cmd "process-metrics AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.process-metrics"
assert_cmd "process-metrics container profile selected" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-process-metrics.service" \
	'apparmor=lite-nas-process-metrics'
assert_cmd "process-metrics host proc mounted read-only" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-process-metrics.service" \
	'/proc:/mnt/host/proc:ro'
assert_cmd "process-metrics host passwd mounted read-only" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-process-metrics.service" \
	'/etc/passwd:/etc/passwd:ro'
assert_cmd "process-metrics host prefix defaults to native root" \
	assert_file_contains "$packaged_config_root/lite-nas/process-metrics.conf" 'host_prefix=/'
assert_cmd "process-metrics package deployment loads its image" \
	assert_file_contains usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh \
	"deploy.processMetrics.deploy \"\" 0 \"\$PACKAGE_ROOT/process-metrics-image.tar\""
assert_cmd "process-metrics container identity backed up" \
	assert_file_contains "$packaged_config_root/lite-nas/backup.d/process-metrics.conf" \
	'path=/etc/lite-nas/process-metrics.env'
assert_cmd "process-metrics Log Analysis source packaged" \
	assert_file "$packaged_config_root/lite-nas/log-analysis/rules.d/process-metrics.json"
assert_cmd "disk-metrics AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.disk-metrics"
assert_cmd "web-gateway AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.web-gateway-container"
assert_cmd "system-metrics-cli AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.system-metrics-cli"
assert_cmd "network-metrics-cli AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.network-metrics-cli"
assert_cmd "zfs-metrics-cli AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.zfs-metrics-cli"
assert_cmd "File Service container AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-file-service"
assert_cmd "Stream Service container AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-stream-service"
assert_cmd "File Writer confined by container AppArmor profile" assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-file-service" 'profile lite-nas-file-service//lite-nas-file-writer'
assert_cmd "File Service host prefix confined by AppArmor" assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-file-service" '/mnt/host/**'
assert_cmd "Stream Service host prefix confined by AppArmor" assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-stream-service" '/mnt/host/** r,'
assert_cmd "File Service AppArmor profile backed up" assert_file_contains "$packaged_config_root/lite-nas/backup.d/apparmor.conf" 'path=/etc/apparmor.d/lite-nas-file-service'
assert_cmd "Stream Service AppArmor profile backed up" assert_file_contains "$packaged_config_root/lite-nas/backup.d/apparmor.conf" 'path=/etc/apparmor.d/lite-nas-stream-service'
assert_cmd "File Service legacy AppArmor profile omitted" assert_file_absent "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.file-service"
assert_cmd "Stream Service legacy AppArmor profile omitted" assert_file_absent "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.stream-service"
assert_cmd "File Writer legacy AppArmor profile omitted" assert_file_absent "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.lite-nas-file-writer"
assert_cmd "system-logging-manager-cli AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.system-logging-manager-cli"
assert_cmd "security-logging-manager-cli AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.security-logging-manager-cli"
assert_cmd "nginx container AppArmor profile packaged" assert_file "$packaged_config_root/apparmor.d/usr.libexec.lite-nas.nginx-container"
assert_cmd "HTTP bridge configuration packaged" assert_file "$packaged_config_root/lite-nas/docker-networks/http.nft"
assert_cmd "HTTP bridge unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-http-network.service"
assert_cmd "HTTP bridge setup packaged" assert_file usr/libexec/lite-nas/scripts/deploy/http-networks.sh
assert_cmd "Host web ingress unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-http-ingress.service"
assert_cmd "Moments geocoder relay packaged" assert_executable usr/libexec/lite-nas/moments-geocoder
assert_cmd "Moments geocoder unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-moments-geocoder.service"
assert_cmd "Host web ingress relay packaged" assert_executable usr/libexec/lite-nas/web-ingress
assert_cmd "Nginx attaches to the Cloudflare bridge" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-nginx.service" '--network=name=cloudflared-docker,ip=172.30.78.3'
assert_cmd "Nginx attaches to the Tailscale bridge" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-nginx.service" '--network=name=tailscale-docker,ip=172.30.77.3'
assert_cmd "nginx container unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-nginx.service"
assert_cmd "nginx image archive packaged" assert_file usr/libexec/lite-nas/nginx-image.tar
assert_cmd "NATS image archive packaged" assert_file usr/libexec/lite-nas/nats-image.tar
assert_cmd "Standalone NATS broker template omitted" assert_file_absent "$packaged_config_root/systemd/system/lite-nas-nats@.service"
assert_cmd "Consolidated NATS unit packaged" assert_file "$packaged_config_root/systemd/system/nats-server.service"
assert_cmd "NATS bridge setup packaged" assert_file usr/libexec/lite-nas/scripts/deploy/nats-networks.sh
assert_cmd "Host CLI NATS relay packaged" assert_executable usr/libexec/lite-nas/nats-cli-relay
assert_cmd "Host CLI NATS relay unit packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-cli-nats.service"
assert_cmd "CLI relay directory keeps a writable ACL mask" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-cli-nats.service" "RuntimeDirectoryMode=0775"
assert_cmd "CLI relay grants socket creation to the mapped NATS user" \
	assert_file_contains "$packaged_config_root/systemd/system/lite-nas-cli-nats.service" \
	"ExecStartPre=/usr/bin/setfacl -m u:\${NATS_UID}:rwx,g::r-x /run/lite-nas-cli-nats"
assert_cmd "Host CLI NATS relay profile packaged" assert_file "$packaged_config_root/apparmor.d/lite-nas-cli-nats"
assert_cmd "CLI relay can read the listener backlog" assert_file_contains "$packaged_config_root/apparmor.d/lite-nas-cli-nats" "/proc/sys/net/core/somaxconn r,"
for nats_role in operational security ai; do
	assert_cmd "NATS $nats_role configuration packaged" assert_file "$packaged_config_root/nats-server/accounts/$nats_role.conf"
done
assert_cmd "Samba image archive packaged" assert_file usr/libexec/lite-nas/samba-image.tar
assert_cmd "NFS image archive packaged" assert_file usr/libexec/lite-nas/nfs-image.tar
assert_cmd "Sharing deploy entry point packaged" assert_file usr/libexec/lite-nas/scripts/deploy-share-managers.sh
assert_cmd "Sharing source broker packaged" assert_executable usr/libexec/lite-nas/share-sources
assert_cmd "Share bridge preparation unit packaged" \
	assert_file "$packaged_config_root/systemd/system/lite-nas-share-network.service"
assert_cmd "Share bridge firewall packaged" \
	assert_file "$packaged_config_root/lite-nas/docker-networks/share.nft"
assert_cmd "Email notifier SMTP socket packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-smtp.socket"
assert_cmd "Email notifier SMTP relay packaged" assert_file "$packaged_config_root/systemd/system/lite-nas-smtp.service"
assert_cmd "Email notifier SMTP network setup packaged" assert_executable usr/libexec/lite-nas/scripts/deploy/smtp-network.sh
assert_cmd "Postfix image archive packaged" assert_file usr/libexec/lite-nas/postfix-image.tar
assert_cmd "nginx Log Analysis rules packaged" assert_file "$packaged_config_root/lite-nas/log-analysis/rules.d/nginx.json"
assert_cmd "nginx main config packaged" assert_file "$packaged_config_root/nginx/nginx.conf"

assert_cmd "PAM config template packaged" assert_file "$packaged_config_root/pam.d/litenas-auth"
assert_cmd "PAM password policy packaged" assert_file "$packaged_config_root/security/pwquality.conf"
assert_cmd "PAM lockout policy packaged" assert_file "$packaged_config_root/security/faillock.conf"
assert_cmd "PAM precheck profile packaged" assert_file "usr/libexec/lite-nas/configs/usr/share/pam-configs/lite-nas-faillock-preauth"
assert_cmd "PAM failed-auth profile packaged" assert_file "usr/libexec/lite-nas/configs/usr/share/pam-configs/lite-nas-faillock-authfail"
assert_cmd "nginx site config template packaged" assert_file "$packaged_config_root/nginx/sites-available/lite-nas-web-gateway.conf"
assert_cmd "web-gateway is the default loopback HTTP virtual host" \
	assert_file_contains "$packaged_config_root/nginx/sites-available/lite-nas-web-gateway.conf" \
	'listen 127.0.0.1:80 default_server;'
assert_cmd "web-gateway accepts cloudflared on IPv6 loopback" \
	assert_file_contains "$packaged_config_root/nginx/sites-available/lite-nas-web-gateway.conf" \
	'listen [::1]:80 default_server;'
assert_cmd "Moments accepts cloudflared on IPv6 loopback" \
	assert_file_contains "$packaged_config_root/nginx/sites-available/lite-nas-moments.conf" \
	'listen [::1]:80;'
assert_cmd "admin password conversation has extended proxy timeout" assert_file_contains "$packaged_config_root/nginx/sites-available/lite-nas-web-gateway.conf" 'proxy_read_timeout 310s;'
assert_cmd "Moments password conversation has extended proxy timeout" assert_file_contains "$packaged_config_root/nginx/sites-available/lite-nas-moments.conf" 'proxy_read_timeout 310s;'
assert_cmd "file-service nginx snippet packaged" assert_file "$packaged_config_root/nginx/snippets/lite-nas-file-service.conf"
assert_cmd "stream-service nginx snippet packaged" assert_file "$packaged_config_root/nginx/snippets/lite-nas-stream-service.conf"
assert_cmd "admin Nginx site includes stream mount" assert_file_contains "$packaged_config_root/nginx/sites-available/lite-nas-web-gateway.conf" 'include /etc/nginx/snippets/lite-nas-stream-service.conf;'
assert_cmd "Moments Nginx site includes stream mount" assert_file_contains "$packaged_config_root/nginx/sites-available/lite-nas-moments.conf" 'include /etc/nginx/snippets/lite-nas-stream-service.conf;'
assert_cmd "file-service nginx snippet forwards browser cookies" assert_file_contains "$packaged_config_root/nginx/snippets/lite-nas-file-service.conf" "proxy_set_header Cookie \$http_cookie;"
assert_cmd "nginx site includes file-service snippet" assert_file_contains "$packaged_config_root/nginx/sites-available/lite-nas-web-gateway.conf" 'include /etc/nginx/snippets/lite-nas-file-service.conf;'
assert_cmd "ufw default config template packaged" assert_file "$packaged_config_root/default/ufw"
assert_cmd "ufw config template packaged" assert_file "$packaged_config_root/ufw/ufw.conf"
assert_cmd "service admin sudoers template packaged" assert_file "$packaged_config_root/sudoers.d/lite-nas-svc-adm"
assert_cmd "service admin sudoers rule uses kill helper" assert_file_contains "$packaged_config_root/sudoers.d/lite-nas-svc-adm" $'\t/usr/libexec/lite-nas/lite-nas-kill-pid'
assert_cmd "auth unit uses root host identity for PAM" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-auth.service" '--user=0:0'
assert_cmd "auth unit preserves host account namespace" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-auth.service" '--userns host'
assert_cmd "auth unit grants shadow ownership capability" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-auth.service" '--cap-add=CHOWN'
assert_cmd "auth unit permits PAM helper transition" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-auth.service" 'NoNewPrivileges=no'
assert_cmd "auth Docker runtime permits PAM helper transition" assert_file_lacks "$packaged_config_root/systemd/system/lite-nas-auth.service" '--security-opt=no-new-privileges'
assert_cmd "users manager Docker runtime permits PAM helper transition" assert_file_lacks "$packaged_config_root/systemd/system/lite-nas-users-manager.service" '--security-opt=no-new-privileges'
assert_cmd "auth unit mounts host account database" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-auth.service" '--volume /etc:/etc:rw'
assert_cmd "auth defaults to traceable conversation logging" assert_file_contains "$packaged_config_root/lite-nas/auth.conf" 'level=info'
assert_cmd "file-service container grants only sudo identity capabilities" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-file-service.service" '--cap-add=SETUID'
assert_cmd "file-service container grants only sudo group capabilities" assert_file_contains "$packaged_config_root/systemd/system/lite-nas-file-service.service" '--cap-add=SETGID'
assert_cmd "zfs admin sudoers template packaged" assert_file "$packaged_config_root/sudoers.d/lite-nas-zfs-adm"
assert_cmd "rbac sudoers template packaged" assert_file "$packaged_config_root/sudoers.d/lite-nas-rbac"
assert_cmd "litenas-integrity legacy sudoers omitted" assert_file_absent "$packaged_config_root/sudoers.d/lite-nas-integrity"
assert_cmd "file-service sudoers template packaged" assert_file "$packaged_config_root/sudoers.d/lite-nas-file-service-commands"
assert_cmd "File Service sudoers permits only image writer command" assert_file_contains "$packaged_config_root/sudoers.d/lite-nas-file-service-commands" '/usr/libexec/lite-nas/lite-nas-file-writer *'
assert_cmd "File Writer host sudoers omitted" assert_file_absent "$packaged_config_root/sudoers.d/lite-nas-file-writer"

assert_cmd "web-gateway index.html packaged" assert_file usr/share/lite-nas/web-gateway/assets/index.html
assert_cmd "web-gateway index.css packaged" assert_file usr/share/lite-nas/web-gateway/assets/index.css
assert_cmd "web-gateway index.js packaged" assert_file usr/share/lite-nas/web-gateway/assets/index.js
assert_cmd "File Explorer index packaged in main package" assert_file usr/share/lite-nas/file-explorer/index.html
assert_cmd "File Explorer nginx snippet packaged in main package" \
	assert_file usr/share/lite-nas/file-explorer/nginx/file-explorer.conf
log.popTask

log.info "Package content checks passed: $checks_passed"
log.info "Validated static package contents: $package_path"
