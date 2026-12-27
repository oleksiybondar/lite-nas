#!/usr/bin/env bash
set -eu

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PACKAGE_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/lite-nas.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/apparmor.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/postfix.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/auth-service.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/rbac-service.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/system-logging-manager.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/security-logging-manager.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/system-email-notifier.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/security-email-notifier.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/network-metrics.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/sensor-monitor.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/process-metrics.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/disk-metrics.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/system-metrics.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/zfs-metrics.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/system-logging-manager-cli.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/security-logging-manager-cli.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/security-automation-cli.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/system-metrics-cli.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/network-metrics-cli.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/zfs-metrics-cli.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/file-service.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/stream-service.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/web-gateway.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/moments.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/backup-restore.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/resources-monitor.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/litenas-integrity.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/security-monitor.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/docker-manager.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/nginx-container.sh"
export LITE_NAS_NGINX_IMAGE_ARCHIVE="$PACKAGE_ROOT/nginx-image.tar"
export LITE_NAS_NATS_IMAGE_ARCHIVE="$PACKAGE_ROOT/nats-image.tar"
export LITE_NAS_POSTFIX_IMAGE_ARCHIVE="$PACKAGE_ROOT/postfix-image.tar"
export LITE_NAS_RBAC_IMAGE_ARCHIVE="$PACKAGE_ROOT/rbac-service-image.tar"
export LITE_NAS_FILE_SERVICE_IMAGE_ARCHIVE="$PACKAGE_ROOT/file-service-image.tar"
export LITE_NAS_STREAM_SERVICE_IMAGE_ARCHIVE="$PACKAGE_ROOT/stream-service-image.tar"
export LITE_NAS_ZFS_METRICS_IMAGE_ARCHIVE="$PACKAGE_ROOT/zfs-metrics-image.tar"
export LITE_NAS_SYSTEM_EMAIL_NOTIFIER_IMAGE_ARCHIVE="$PACKAGE_ROOT/system-email-notifier-image.tar"
export LITE_NAS_SECURITY_EMAIL_NOTIFIER_IMAGE_ARCHIVE="$PACKAGE_ROOT/security-email-notifier-image.tar"
export LITE_NAS_SYSTEM_LOGGING_MANAGER_IMAGE_ARCHIVE="$PACKAGE_ROOT/system-logging-manager-image.tar"
export LITE_NAS_SECURITY_LOGGING_MANAGER_IMAGE_ARCHIVE="$PACKAGE_ROOT/security-logging-manager-image.tar"
export LITE_NAS_SYSTEM_METRICS_IMAGE_ARCHIVE="$PACKAGE_ROOT/system-metrics-image.tar"
export LITE_NAS_NETWORK_METRICS_IMAGE_ARCHIVE="$PACKAGE_ROOT/network-metrics-image.tar"
export LITE_NAS_PROCESS_METRICS_IMAGE_ARCHIVE="$PACKAGE_ROOT/process-metrics-image.tar"
export LITE_NAS_DISK_METRICS_IMAGE_ARCHIVE="$PACKAGE_ROOT/disk-metrics-image.tar"
export LITE_NAS_SENSOR_MONITOR_IMAGE_ARCHIVE="$PACKAGE_ROOT/sensor-monitor-image.tar"
export LITE_NAS_LOG_ANALYSIS_IMAGE_ARCHIVE="$PACKAGE_ROOT/log-analysis-image.tar"
export LITE_NAS_ANTIVIRUS_IMAGE_ARCHIVE="$PACKAGE_ROOT/antivirus-image.tar"
export USB_MANAGER_IMAGE_ARCHIVE="$PACKAGE_ROOT/usb-manager-image.tar"
export LITE_NAS_MOUNT_MONITOR_IMAGE_ARCHIVE="$PACKAGE_ROOT/mount-monitor-image.tar"
export LITE_NAS_SERVICE_METRICS_IMAGE_ARCHIVE="$PACKAGE_ROOT/service-metrics-image.tar"
export LITE_NAS_SESSION_MANAGER_IMAGE_ARCHIVE="$PACKAGE_ROOT/session-manager-image.tar"
export LITE_NAS_SYSTEM_SERVICE_MONITOR_IMAGE_ARCHIVE="$PACKAGE_ROOT/system-service-monitor-image.tar"
export LITE_NAS_SERVICE_WATCHDOG_IMAGE_ARCHIVE="$PACKAGE_ROOT/service-watchdog-image.tar"
export LITE_NAS_SERVICES_MANAGER_IMAGE_ARCHIVE="$PACKAGE_ROOT/services-manager-image.tar"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/journal-manager.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/usb-manager.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/systemd-management-services.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/zfs-manager.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/users-manager.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/share-managers.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/network-management.sh"
# shellcheck disable=SC1091
source "$PACKAGE_ROOT/scripts/deploy/restart-affected-services.sh"

# Package maintainer execution should not inherit pipefail from sourced helpers.
# Some platform tools intentionally close pipes early, which is benign during install.
set +o pipefail

run_mode="full"
manage_nats_config=1

usage() {
	cat <<'MSG'
Usage: scripts/runtime/deploy-package-runtime.sh [options]

Options:
  --mode MODE         Runtime mode: full (default) or validate.
  --no-nats-config    Keep current NATS configuration unchanged during bootstrap.
  -h, --help          Show this help.
MSG
}

deploy_runtime_files_without_start() {
	local api_image_tag=""
	local processor_image_tag=""
	local captions_image_tag=""
	local vectors_image_tag=""
	local translate_image_tag=""
	deploy.authService.deploy "" 0 "$PACKAGE_ROOT/auth-service-image.tar"
	deploy.rbacService.deploy "" 0 "$PACKAGE_ROOT/rbac-service-image.tar"
	deploy.systemLoggingManager.deploy "$PACKAGE_ROOT/system-logging-manager" 0
	deploy.securityLoggingManager.deploy "$PACKAGE_ROOT/security-logging-manager" 0
	deploy.systemEmailNotifier.deploy "$PACKAGE_ROOT/system-email-notifier" 0
	deploy.securityEmailNotifier.deploy "$PACKAGE_ROOT/security-email-notifier" 0
	deploy.networkMetrics.deploy "$PACKAGE_ROOT/network-metrics" 0
	deploy.networkManagement.installServices "$PACKAGE_ROOT/network-managers" "$PACKAGE_ROOT"
	deploy.sensorMonitor.deploy "" 0 "$PACKAGE_ROOT/sensor-monitor-image.tar"
	deploy.processMetrics.deploy "" 0 "$PACKAGE_ROOT/process-metrics-image.tar"
	deploy.diskMetrics.deploy "" 0 "$PACKAGE_ROOT/disk-metrics-image.tar"
	deploy.systemdManagementServices.deploy "service-metrics" "" 0
	deploy.systemMetrics.deploy "$PACKAGE_ROOT/system-metrics" 0
	deploy.zfsMetrics.deploy "$PACKAGE_ROOT/zfs-metrics" 0 "$PACKAGE_ROOT/zfs-metrics-image.tar"
	deploy.systemLoggingManagerCLI.deploy "$PACKAGE_ROOT/system-logging-manager-cli"
	deploy.securityLoggingManagerCLI.deploy "$PACKAGE_ROOT/security-logging-manager-cli"
	deploy.securityAutomationCLI.deploy "$PACKAGE_ROOT/security-automation-cli"
	deploy.systemMetricsCLI.deploy "$PACKAGE_ROOT/system-metrics-cli"
	deploy.networkMetricsCLI.deploy "$PACKAGE_ROOT/network-metrics-cli"
	deploy.zfsMetricsCLI.deploy "$PACKAGE_ROOT/zfs-metrics-cli"
	deploy.fileService.deploy "" 0 "$PACKAGE_ROOT/file-service-image.tar"
	deploy.streamService.deploy "" 0 "$PACKAGE_ROOT/stream-service-image.tar"
	deploy.webGateway.deploy "" 0 "$PACKAGE_ROOT/web-gateway-image.tar"
	api_image_tag="$(cat "$PACKAGE_ROOT/moments-image-tag")"
	processor_image_tag="$(cat "$PACKAGE_ROOT/moments-media-processor-image-tag")"
	captions_image_tag="$(cat "$PACKAGE_ROOT/moments-captions-image-tag")"
	vectors_image_tag="$(cat "$PACKAGE_ROOT/moments-vectors-image-tag")"
	translate_image_tag="$(cat "$PACKAGE_ROOT/moments-translate-image-tag")"
	deploy.moments.deploy "$PACKAGE_ROOT/moments-assets" 0 \
		"$PACKAGE_ROOT/moments-model-images.tar.zst" "$api_image_tag" "$processor_image_tag" \
		"$captions_image_tag" "$vectors_image_tag" "$translate_image_tag"
	deploy.backupRestore.deploy "" 0 "$PACKAGE_ROOT/backup-restore-image.tar"
	deploy.installExecutable "$PACKAGE_ROOT/backup-restore-cli" /usr/libexec/lite-nas/backup-restore-cli root root
	ln -sfn /usr/libexec/lite-nas/backup-restore-cli /usr/bin/backup-restore-cli
	apparmor_parser -r /etc/apparmor.d/usr.libexec.lite-nas.backup-restore-cli
	deploy.resourcesMonitor.deploy "" 0 "$PACKAGE_ROOT/resources-monitor-image.tar"
	deploy.liteNASIntegrity.deploy "" 0 "$PACKAGE_ROOT/litenas-integrity-image.tar"
	deploy.systemdManagementServices.deploy "mount-monitor" "" 0
	deploy.securityMonitor.deploy "antivirus" "" 0
	deploy.systemdManagementServices.deploy "system-service-monitor" "" 0
	deploy.systemdManagementServices.deploy "service-watchdog" "" 0
	deploy.systemdManagementServices.deploy "services-manager" "" 0
	deploy.dockerManager.deploy "" 0 "$PACKAGE_ROOT/docker-manager-image.tar"
	deploy.nginxContainer.deploy 0 "$PACKAGE_ROOT/nginx-image.tar"
	deploy.zfsManager.deploy "$PACKAGE_ROOT/zfs-manager" 0 "$PACKAGE_ROOT/zfs-manager-image.tar"
	deploy.usersManager.deploy "$PACKAGE_ROOT/users-manager" 0 "$PACKAGE_ROOT/users-manager-image.tar"
	deploy.systemdManagementServices.deploy "session-manager" "" 0
	deploy.journalManager.deploy "" 0 "$PACKAGE_ROOT/journal-manager-image.tar"
	deploy.usbManager.deploy "" 0 "$PACKAGE_ROOT/usb-manager-image.tar"
	deploy.securityMonitor.deploy "log-analysis" "$PACKAGE_ROOT/log-analysis" 0
	deploy.securityMonitor.deploy "network-security" "" 0 "$PACKAGE_ROOT/network-security-image.tar"
	deploy.securityMonitor.deploy "security-automation" "$PACKAGE_ROOT/security-automation" 0 "$PACKAGE_ROOT/security-automation-image.tar"
	deploy.securityMonitor.deploy "operational-safety-automation" "$PACKAGE_ROOT/operational-safety-automation" 0 "$PACKAGE_ROOT/operational-safety-automation-image.tar"
}

while [ "$#" -gt 0 ]; do
	case "$1" in
	--mode)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --mode"
			usage >&2
			exit 2
		fi
		run_mode="$2"
		shift 2
		;;
	--no-nats-config)
		manage_nats_config=0
		shift
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		log.error "Unknown option: $1"
		usage >&2
		exit 2
		;;
	esac
done

case "$run_mode" in
full | validate) ;;
*)
	log.error "Unsupported --mode value: $run_mode"
	usage >&2
	exit 2
	;;
esac

sudo.guard.requireRoot "scripts/runtime/deploy-package-runtime.sh"

deploy.liteNAS.requireTools
deploy.apparmor.requireTools
deploy.authService.requireTools
deploy.rbacService.requireTools
deploy.systemLoggingManager.requireTools
deploy.securityLoggingManager.requireTools
deploy.systemEmailNotifier.requireTools
deploy.securityEmailNotifier.requireTools
deploy.networkMetrics.requireTools
deploy.processMetrics.requireTools
deploy.diskMetrics.requireTools
deploy.systemMetrics.requireTools
deploy.zfsMetrics.requireTools
deploy.systemLoggingManagerCLI.requireTools
deploy.securityLoggingManagerCLI.requireTools
for tool in getent groupadd id useradd usermod install ln chmod realpath; do
	log.requireCommand "$tool" "Install the required security automation CLI tooling and retry."
done
deploy.systemMetricsCLI.requireTools
deploy.networkMetricsCLI.requireTools
deploy.sensorMonitor.requireTools
deploy.zfsMetricsCLI.requireTools
deploy.fileService.requireTools
deploy.streamService.requireTools
deploy.webGateway.requireTools
deploy.backupRestore.requireTools
deploy.resourcesMonitor.requireTools
deploy.liteNASIntegrity.requireTools
deploy.securityMonitor.requireTools

if [ "$run_mode" = "validate" ]; then
	log.pushTask "Deploying LiteNAS package runtime in validate mode"
	export LITE_NAS_PACKAGE_VALIDATE=1
	export LITE_NAS_WEB_GATEWAY_ASSETS_SOURCE="$PACKAGE_ROOT/admin-panel-assets"
	deploy.apparmor.deploy 0
	deploy.infrastructure.webIngress
	deploy.infrastructure.nats "$LITE_NAS_NATS_IMAGE_ARCHIVE"
	deploy.infrastructure.postfix "$LITE_NAS_POSTFIX_IMAGE_ARCHIVE"
	deploy.postfix.installConfig
	deploy_runtime_files_without_start
	bash "$PACKAGE_ROOT/scripts/deploy/performance-profiles.sh"
	/usr/sbin/set-lite-nas-performance-profile --configured --no-restart
	deploy.normalizeEtcPermissions /etc
	log.popTask
	log.info "LiteNAS package runtime validation deployment completed."
	exit 0
fi

log.pushTask "Bootstrapping LiteNAS runtime prerequisites"
deploy.liteNAS.bootstrap "$manage_nats_config"
deploy.liteNAS.addRegularUsersToOperatorGroup
log.popTask

export LITE_NAS_WEB_GATEWAY_ASSETS_SOURCE="$PACKAGE_ROOT/admin-panel-assets"

log.pushTask "Deploying LiteNAS runtime files without service start"
deploy_runtime_files_without_start
bash "$PACKAGE_ROOT/scripts/deploy/performance-profiles.sh"
/usr/sbin/set-lite-nas-performance-profile --configured --no-restart
log.popTask

log.pushTask "Normalizing deployed LiteNAS permissions"
deploy.normalizeEtcPermissions /etc
log.popTask

deploy.nginx.validateConfig

log.pushTask "Restarting dependency services"
deploy.restartAffectedServices
log.popTask

log.pushTask "Starting LiteNAS services"
deploy.containerizedGoService.activateLogAnalysisForwarding
systemctl daemon-reload
LITE_NAS_SYSTEMD_UNITS_RELOADED=1
export LITE_NAS_SYSTEMD_UNITS_RELOADED
systemctl enable --now lite-nas-before-startup.service
deploy.enableAndRefreshService zfs-arc-limits.service
deploy.enableAndRefreshService lite-nas-zram-manager.service
deploy.authService.enableAndStart
deploy.rbacService.enableAndStart
deploy.systemLoggingManager.enableAndStart
deploy.securityLoggingManager.enableAndStart
deploy.systemEmailNotifier.enableAndStart
deploy.securityEmailNotifier.enableAndStart
deploy.networkMetrics.enableAndStart
deploy.sensorMonitor.enableAndStart
deploy.processMetrics.enableAndStart
deploy.diskMetrics.enableAndStart
deploy.enableAndRefreshService "lite-nas-service-metrics.service"
deploy.systemMetrics.enableAndStart
deploy.zfsMetrics.enableAndStart
deploy.webGateway.enableAndStart
deploy.moments.enableAndStart
deploy.enableAndRefreshService "lite-nas-backup-restore.service"
deploy.enableAndRefreshService "lite-nas-file-service.service"
deploy.enableAndRefreshService "lite-nas-stream-service.service"
deploy.resourcesMonitor.enableAndStart
deploy.liteNASIntegrity.enableAndStart
deploy.enableAndRefreshService "lite-nas-mount-monitor.service"
deploy.enableAndRefreshService "lite-nas-antivirus.service"
deploy.enableAndRefreshService "lite-nas-antivirus-updater.timer"
deploy.enableAndRefreshService "lite-nas-system-service-monitor.service"
deploy.enableAndRefreshService "lite-nas-services-manager.service"
deploy.enableAndRefreshService "lite-nas-docker-manager.service"
systemctl disable --now nginx.service 2>/dev/null || true
deploy.enableAndRefreshService "lite-nas-nginx.service"
deploy.enableAndRefreshService "lite-nas-zfs-manager.service"
deploy.enableAndRefreshService "lite-nas-users-manager.service"
deploy.enableAndRefreshService "lite-nas-session-manager.service"
deploy.enableAndRefreshService "lite-nas-journal-manager.service"
deploy.enableAndRefreshService "lite-nas-usb-manager.service"
deploy.securityMonitor.refreshLogAnalysis
deploy.networkManagement.startServices
deploy.enableAndRefreshService "lite-nas-network-security.service"
deploy.enableAndRefreshService "lite-nas-security-automation.service"
deploy.enableAndRefreshService "lite-nas-operational-safety-automation.service"
# Fresh package installs initialize loopback-only sharing on explicit opt-in.
# Upgrades reuse the existing roots and leave staged, disabled containers stopped.
if [ "${LITE_NAS_INIT_SHARING:-0}" = 1 ]; then
	"$PACKAGE_ROOT/scripts/deploy-share-managers.sh" --image-archives "$PACKAGE_ROOT" --init-sharing
elif [ -n "$(deploy.sharing.savedRoot samba)" ] && [ -n "$(deploy.sharing.savedRoot nfs)" ]; then
	sharing_flags=(--image-archives "$PACKAGE_ROOT")
	if ! systemctl is-enabled --quiet lite-nas-samba.service && ! systemctl is-enabled --quiet lite-nas-nfs.service; then
		sharing_flags+=(--no-start)
	fi
	"$PACKAGE_ROOT/scripts/deploy-share-managers.sh" "${sharing_flags[@]}"
fi

deploy.liteNAS.deployOptionalTunnels
"$PACKAGE_ROOT/scripts/deploy/postgresql-container.sh" --package-upgrade
/usr/sbin/set-lite-nas-performance-profile --configured
deploy.enableAndRefreshService "lite-nas-service-watchdog.service"
log.popTask

# Re-exec once after the package has finished changing units and starting services.
systemctl daemon-reexec

deploy.moments.removeOldImages \
	"$(cat "$PACKAGE_ROOT/moments-image-tag")" \
	"$(cat "$PACKAGE_ROOT/moments-media-processor-image-tag")" \
	"$(cat "$PACKAGE_ROOT/moments-captions-image-tag")" \
	"$(cat "$PACKAGE_ROOT/moments-vectors-image-tag")" \
	"$(cat "$PACKAGE_ROOT/moments-translate-image-tag")"

log.info "LiteNAS package runtime deployment completed."
