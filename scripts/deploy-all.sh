#!/usr/bin/env bash
set -euo pipefail

ENTRYPOINT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/lite-nas.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/auth-service.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/rbac-service.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/system-logging-manager.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/security-logging-manager.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/system-email-notifier.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/security-email-notifier.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/network-metrics.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/sensor-monitor.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/process-metrics.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/backup-restore.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/disk-metrics.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/system-metrics.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/zfs-metrics.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/system-logging-manager-cli.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/security-logging-manager-cli.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/security-automation-cli.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/system-metrics-cli.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/network-metrics-cli.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/zfs-metrics-cli.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/file-service.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/stream-service.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/web-gateway.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/share-managers.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/moments.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/file-explorer.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/docker-manager-ui.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/network-management.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/zfs-manager-ui.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/users-manager-ui.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/security-tasks-ui.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/usbguard-ui.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/backup-restore-ui.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/automation-ui.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/resources-monitor.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/litenas-integrity.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/security-monitor.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/journal-manager.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/usb-manager.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/systemd-management-services.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/docker-manager.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/zfs-manager.sh"
# shellcheck disable=SC1091
source "$ENTRYPOINT_DIR/deploy/users-manager.sh"

auth_service_binary=""
rbac_service_binary=""
system_logging_manager_binary=""
security_logging_manager_binary=""
system_email_notifier_binary=""
security_email_notifier_binary=""
network_metrics_binary=""
sensor_monitor_binary=""
process_metrics_binary=""
backup_restore_binary=""
disk_metrics_binary=""
service_metrics_binary=""
system_metrics_binary=""
zfs_metrics_binary=""
system_logging_manager_cli_binary=""
security_logging_manager_cli_binary=""
security_automation_cli_binary=""
system_metrics_cli_binary=""
network_metrics_cli_binary=""
zfs_metrics_cli_binary=""
file_writer_binary=""
file_service_binary=""
stream_service_binary=""
web_gateway_binary=""
moments_assets=""
moments_model_images=""
moments_api_image_tag=""
moments_processor_image_tag=""
moments_captions_image_tag=""
moments_vectors_image_tag=""
moments_translate_image_tag=""
admin_panel_assets=""
file_explorer_assets=""
docker_manager_ui_assets=""
zfs_manager_ui_assets=""
users_manager_ui_assets=""
security_tasks_ui_assets=""
usbguard_ui_assets=""
backup_restore_ui_assets=""
automation_ui_assets=""
resources_monitor_binary=""
litenas_integrity_binary=""
mount_monitor_binary=""
antivirus_binary=""
system_service_monitor_binary=""
service_watchdog_binary=""
services_manager_binary=""
docker_manager_binary=""
zfs_manager_binary=""
users_manager_binary=""
session_manager_binary=""
journal_manager_binary=""
usb_manager_binary=""
log_analysis_binary=""
security_automation_binary=""
operational_safety_automation_binary=""
initialize_sharing=0
samba_root=""
nfs_root=""
sharing_artifacts=""
should_bootstrap=1
manage_nats_config=1
should_start=1

usage() {
	cat <<'MSG'
Usage: scripts/deploy-all.sh [options]

Options:
  --auth-service-binary PATH      Use an existing binary to build the auth-service image.
  --rbac-service-binary PATH      Install an existing rbac-service binary.
  --system-logging-manager-binary PATH
                                  Install an existing system-logging-manager binary.
  --security-logging-manager-binary PATH
                                  Install an existing security-logging-manager binary.
  --system-email-notifier-binary PATH
                                  Install an existing system-email-notifier binary.
  --security-email-notifier-binary PATH
                                  Install an existing security-email-notifier binary.
  --network-metrics-binary PATH   Install an existing network-metrics binary.
  --sensor-monitor-binary PATH    Install an existing sensor-monitor binary.
  --process-metrics-binary PATH   Install an existing process-metrics binary.
  --backup-restore-binary PATH    Install an existing backup-restore binary.
  --disk-metrics-binary PATH      Install an existing disk-metrics binary.
  --service-metrics-binary PATH   Install an existing service-metrics binary.
  --system-metrics-binary PATH    Install an existing system-metrics binary.
  --zfs-metrics-binary PATH       Install an existing zfs-metrics binary.
  --system-logging-manager-cli-binary PATH
                                  Install an existing system-logging-manager-cli binary.
  --security-logging-manager-cli-binary PATH
                                  Install an existing security-logging-manager-cli binary.
  --system-metrics-cli-binary PATH
                                  Install an existing system-metrics-cli binary.
  --network-metrics-cli-binary PATH
                                  Install an existing network-metrics-cli binary.
  --zfs-metrics-cli-binary PATH   Install an existing zfs-metrics-cli binary.
  --file-writer-binary PATH       Install an existing lite-nas-file-writer binary.
  --file-service-binary PATH      Install an existing file-service binary.
  --stream-service-binary PATH    Install an existing stream-service binary.
  --web-gateway-binary PATH       Install an existing web-gateway binary.
  --init-sharing                 Initialize empty loopback-only shares on a fresh host.
  --samba-root PATH               Mount the approved Samba data root.
  --nfs-root PATH                 Mount the approved NFS data root.
  --sharing-artifacts PATH        Use the sharing binaries from a build-all output directory.
  --moments-assets PATH           Install existing Moments Vite build output.
  --moments-model-images PATH     Install the target architecture's compressed Moments service image archive.
  --admin-panel-assets PATH       Install existing admin-panel Vite build output.
  --file-explorer-assets PATH     Install existing File Explorer Vite build output.
  --docker-manager-ui-assets PATH Install existing Docker Manager Vite build output.
  --zfs-manager-ui-assets PATH    Install existing ZFS Manager Vite build output.
  --users-manager-ui-assets PATH  Install existing Users Manager Vite build output.
  --security-tasks-ui-assets PATH Install existing Security Tasks Vite build output.
  --usbguard-ui-assets PATH Install existing USBGuard Vite build output.
  --backup-restore-ui-assets PATH Install existing Backup and Restore Vite build output.
  --automation-ui-assets PATH Install existing Automation Vite build output.
  --resources-monitor-binary PATH Install an existing resources-monitor binary.
  --litenas-integrity-binary PATH Use an existing binary to build the Integrity image.
  --mount-monitor-binary PATH Install an existing mount-monitor binary.
  --antivirus-binary PATH Install an existing antivirus binary.
  --system-service-monitor-binary PATH Install an existing system-service-monitor binary.
  --service-watchdog-binary PATH Install an existing service-watchdog binary.
  --services-manager-binary PATH Install an existing services-manager binary.
  --docker-manager-binary PATH Install an existing docker-manager binary.
  --zfs-manager-binary PATH    Install an existing zfs-manager binary.
  --users-manager-binary PATH  Install an existing users-manager binary.
  --session-manager-binary PATH Install an existing session-manager binary.
  --journal-manager-binary PATH Install an existing journal-manager binary.
  --usb-manager-binary PATH Use an existing binary to build the USB Manager image.
  --log-analysis-binary PATH Install an existing log-analysis binary.
  --network-security-binary PATH Install an existing network-security binary.
  --security-automation-binary PATH Install an existing security-automation binary.
  --operational-safety-automation-binary PATH Install an existing operational-safety-automation binary.
  --security-automation-cli-binary PATH Install an existing security-automation CLI binary.
  --no-start                      Install files but do not enable or start services.
  --skip-bootstrap                Skip shared config, certificates, and NATS restart.
  --no-nats-config                Keep the current NATS configuration unchanged during bootstrap.
  -h, --help                      Show this help.
MSG
}

while [ "$#" -gt 0 ]; do
	case "$1" in
	--auth-service-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --auth-service-binary"
			usage >&2
			exit 2
		fi
		auth_service_binary="$2"
		shift 2
		;;
	--rbac-service-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --rbac-service-binary"
			usage >&2
			exit 2
		fi
		rbac_service_binary="$2"
		shift 2
		;;
	--system-metrics-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --system-metrics-binary"
			usage >&2
			exit 2
		fi
		system_metrics_binary="$2"
		shift 2
		;;
	--network-metrics-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --network-metrics-binary"
			usage >&2
			exit 2
		fi
		network_metrics_binary="$2"
		shift 2
		;;
	--sensor-monitor-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --sensor-monitor-binary"
			usage >&2
			exit 2
		fi
		sensor_monitor_binary="$2"
		shift 2
		;;
	--process-metrics-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --process-metrics-binary"
			usage >&2
			exit 2
		fi
		process_metrics_binary="$2"
		shift 2
		;;
	--backup-restore-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --backup-restore-binary"
			usage >&2
			exit 2
		fi
		backup_restore_binary="$2"
		shift 2
		;;
	--disk-metrics-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --disk-metrics-binary"
			usage >&2
			exit 2
		fi
		disk_metrics_binary="$2"
		shift 2
		;;
	--service-metrics-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --service-metrics-binary"
			usage >&2
			exit 2
		fi
		service_metrics_binary="$2"
		shift 2
		;;
	--zfs-metrics-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --zfs-metrics-binary"
			usage >&2
			exit 2
		fi
		zfs_metrics_binary="$2"
		shift 2
		;;
	--system-logging-manager-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --system-logging-manager-binary"
			usage >&2
			exit 2
		fi
		system_logging_manager_binary="$2"
		shift 2
		;;
	--security-logging-manager-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --security-logging-manager-binary"
			usage >&2
			exit 2
		fi
		security_logging_manager_binary="$2"
		shift 2
		;;
	--system-email-notifier-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --system-email-notifier-binary"
			deploy.all.usage >&2
			exit 2
		fi
		system_email_notifier_binary="$2"
		shift 2
		;;
	--security-email-notifier-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --security-email-notifier-binary"
			deploy.all.usage >&2
			exit 2
		fi
		security_email_notifier_binary="$2"
		shift 2
		;;
	--system-logging-manager-cli-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --system-logging-manager-cli-binary"
			usage >&2
			exit 2
		fi
		system_logging_manager_cli_binary="$2"
		shift 2
		;;
	--security-logging-manager-cli-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --security-logging-manager-cli-binary"
			usage >&2
			exit 2
		fi
		security_logging_manager_cli_binary="$2"
		shift 2
		;;
	--system-metrics-cli-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --system-metrics-cli-binary"
			usage >&2
			exit 2
		fi
		system_metrics_cli_binary="$2"
		shift 2
		;;
	--network-metrics-cli-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --network-metrics-cli-binary"
			usage >&2
			exit 2
		fi
		network_metrics_cli_binary="$2"
		shift 2
		;;
	--zfs-metrics-cli-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --zfs-metrics-cli-binary"
			usage >&2
			exit 2
		fi
		zfs_metrics_cli_binary="$2"
		shift 2
		;;
	--file-writer-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --file-writer-binary"
			usage >&2
			exit 2
		fi
		file_writer_binary="$2"
		shift 2
		;;
	--file-service-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --file-service-binary"
			usage >&2
			exit 2
		fi
		file_service_binary="$2"
		shift 2
		;;
	--stream-service-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --stream-service-binary"
			exit 2
		fi
		stream_service_binary="$2"
		shift 2
		;;
	--init-sharing)
		initialize_sharing=1
		shift
		;;
	--samba-root | --nfs-root | --sharing-artifacts)
		if [ -z "${2:-}" ] || [[ "$2" == --* ]]; then
			log.error "Missing value for $1"
			exit 2
		fi
		case "$1" in
		--samba-root) samba_root="$2" ;;
		--nfs-root) nfs_root="$2" ;;
		--sharing-artifacts) sharing_artifacts="$2" ;;
		esac
		shift 2
		;;
	--web-gateway-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --web-gateway-binary"
			usage >&2
			exit 2
		fi
		web_gateway_binary="$2"
		shift 2
		;;
	--moments-assets)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --moments-assets"
			exit 2
		fi
		moments_assets="$2"
		shift 2
		;;
	--moments-model-images)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for $1"
			exit 2
		fi
		moments_model_images="$2"
		shift 2
		;;
	--admin-panel-assets)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --admin-panel-assets"
			usage >&2
			exit 2
		fi
		admin_panel_assets="$2"
		shift 2
		;;
	--file-explorer-assets)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --file-explorer-assets"
			usage >&2
			exit 2
		fi
		file_explorer_assets="$2"
		shift 2
		;;
	--docker-manager-ui-assets)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --docker-manager-ui-assets"
			usage >&2
			exit 2
		fi
		docker_manager_ui_assets="$2"
		shift 2
		;;
	--zfs-manager-ui-assets)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --zfs-manager-ui-assets"
			exit 2
		fi
		zfs_manager_ui_assets="$2"
		shift 2
		;;
	--users-manager-ui-assets)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --users-manager-ui-assets"
			exit 2
		fi
		users_manager_ui_assets="$2"
		shift 2
		;;
	--security-tasks-ui-assets)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --security-tasks-ui-assets"
			usage >&2
			exit 2
		fi
		security_tasks_ui_assets="$2"
		shift 2
		;;
	--usbguard-ui-assets)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --usbguard-ui-assets"
			usage >&2
			exit 2
		fi
		usbguard_ui_assets="$2"
		shift 2
		;;
	--backup-restore-ui-assets)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --backup-restore-ui-assets"
			usage >&2
			exit 2
		fi
		backup_restore_ui_assets="$2"
		shift 2
		;;
	--automation-ui-assets)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --automation-ui-assets"
			usage >&2
			exit 2
		fi
		automation_ui_assets="$2"
		shift 2
		;;
	--resources-monitor-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --resources-monitor-binary"
			usage >&2
			exit 2
		fi
		resources_monitor_binary="$2"
		shift 2
		;;
	--litenas-integrity-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --litenas-integrity-binary"
			usage >&2
			exit 2
		fi
		litenas_integrity_binary="$2"
		shift 2
		;;
	--mount-monitor-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --mount-monitor-binary"
			usage >&2
			exit 2
		fi
		mount_monitor_binary="$2"
		shift 2
		;;
	--antivirus-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --antivirus-binary"
			usage >&2
			exit 2
		fi
		antivirus_binary="$2"
		shift 2
		;;
	--system-service-monitor-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --system-service-monitor-binary"
			usage >&2
			exit 2
		fi
		system_service_monitor_binary="$2"
		shift 2
		;;
	--service-watchdog-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --service-watchdog-binary"
			usage >&2
			exit 2
		fi
		service_watchdog_binary="$2"
		shift 2
		;;
	--services-manager-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --services-manager-binary"
			exit 2
		fi
		services_manager_binary="$2"
		shift 2
		;;
	--docker-manager-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --docker-manager-binary"
			exit 2
		fi
		docker_manager_binary="$2"
		shift 2
		;;
	--zfs-manager-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --zfs-manager-binary"
			exit 2
		fi
		zfs_manager_binary="$2"
		shift 2
		;;
	--users-manager-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --users-manager-binary"
			exit 2
		fi
		users_manager_binary="$2"
		shift 2
		;;
	--session-manager-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --session-manager-binary"
			exit 2
		fi
		session_manager_binary="$2"
		shift 2
		;;
	--journal-manager-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --journal-manager-binary"
			exit 2
		fi
		journal_manager_binary="$2"
		shift 2
		;;
	--usb-manager-binary)
		if [ "$#" -lt 2 ]; then
			log.error "Missing value for --usb-manager-binary"
			exit 64
		fi
		usb_manager_binary="$2"
		shift 2
		;;
	--log-analysis-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --log-analysis-binary"
			usage >&2
			exit 2
		fi
		log_analysis_binary="$2"
		shift 2
		;;
	--network-security-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --network-security-binary"
			usage >&2
			exit 2
		fi
		network_security_binary="$2"
		shift 2
		;;
	--security-automation-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --security-automation-binary"
			usage >&2
			exit 2
		fi
		security_automation_binary="$2"
		shift 2
		;;
	--operational-safety-automation-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --operational-safety-automation-binary"
			usage >&2
			exit 2
		fi
		operational_safety_automation_binary="$2"
		shift 2
		;;
	--security-automation-cli-binary)
		if [ -z "${2:-}" ]; then
			log.error "Missing value for --security-automation-cli-binary"
			usage >&2
			exit 2
		fi
		security_automation_cli_binary="$2"
		shift 2
		;;
	--no-start)
		should_start=0
		shift
		;;
	--skip-bootstrap)
		should_bootstrap=0
		shift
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

sudo.guard.requireRoot "scripts/deploy-all.sh"

# Reuse roots from an existing sharing deployment.
deploy_sharing=0
if [ "$initialize_sharing" = 1 ]; then
	if [ -n "$samba_root" ] || [ -n "$nfs_root" ]; then
		log.error "--init-sharing uses its own empty data directories."
		exit 2
	fi
	deploy.sharing.checkInitialization
	deploy_sharing=1
else
	if [ -z "$samba_root" ] && [ -z "$nfs_root" ]; then
		samba_root="$(deploy.sharing.savedRoot samba)"
		nfs_root="$(deploy.sharing.savedRoot nfs)"
	fi
	if [ -n "$samba_root" ] || [ -n "$nfs_root" ] || [ -n "$sharing_artifacts" ]; then
		for share_root in "$samba_root" "$nfs_root"; do
			if [[ ! "$share_root" =~ ^/[A-Za-z0-9._/-]+$ || ! -d "$share_root" || "$(realpath -- "$share_root")" != "$share_root" ]]; then
				log.error "Provide both --samba-root and --nfs-root as canonical absolute directories."
				exit 2
			fi
		done
		deploy_sharing=1
	fi
fi
if [ "$deploy_sharing" = 1 ] && [ "$should_start" = 1 ]; then
	for native_unit in smbd.service nmbd.service samba-ad-dc.service nfs-kernel-server.service nfs-server.service; do
		if systemctl is-active --quiet "$native_unit"; then
			log.error "Native share unit is active: $native_unit. Use --no-start to stage before cutover."
			exit 1
		fi
	done
fi
deploy.liteNAS.requireTools
deploy.authService.requireTools
deploy.rbacService.requireTools
deploy.systemLoggingManager.requireTools
deploy.securityLoggingManager.requireTools
deploy.systemEmailNotifier.requireTools
deploy.securityEmailNotifier.requireTools
deploy.networkMetrics.requireTools
deploy.sensorMonitor.requireTools
deploy.diskMetrics.requireTools
deploy.systemMetrics.requireTools
deploy.zfsMetrics.requireTools
deploy.systemLoggingManagerCLI.requireTools
deploy.securityLoggingManagerCLI.requireTools
deploy.systemMetricsCLI.requireTools
deploy.networkMetricsCLI.requireTools
deploy.zfsMetricsCLI.requireTools
deploy.fileService.requireTools
deploy.webGateway.requireTools
deploy.resourcesMonitor.requireTools
deploy.liteNASIntegrity.requireTools
deploy.securityMonitor.requireTools

LITE_NAS_LOCAL_SOURCE_DEPLOY=1
if [ "$should_bootstrap" -eq 1 ] && [ "$LITE_NAS_LOCAL_SOURCE_DEPLOY" = "1" ]; then
	deploy.hostContainerCleanup.preflight
fi

if [ -n "$sharing_artifacts" ]; then
	sharing_artifacts="$(realpath -- "$sharing_artifacts")"
	for binary in share-container samba-manager nfs-manager; do
		if [ ! -x "$sharing_artifacts/share-managers/$binary" ]; then
			log.error "Missing sharing artifact: $sharing_artifacts/share-managers/$binary"
			exit 1
		fi
	done
	build.cleanLocalArtifactsOnce "$sharing_artifacts"
else
	build.cleanLocalArtifactsOnce
fi
tmp_dir=""
if [ -z "$auth_service_binary" ] || [ -z "$rbac_service_binary" ] || [ -z "$system_logging_manager_binary" ] || [ -z "$security_logging_manager_binary" ] || [ -z "$network_metrics_binary" ] || [ -z "$sensor_monitor_binary" ] || [ -z "$disk_metrics_binary" ] || [ -z "$service_metrics_binary" ] || [ -z "$system_metrics_binary" ] || [ -z "$zfs_metrics_binary" ] || [ -z "$system_logging_manager_cli_binary" ] || [ -z "$security_logging_manager_cli_binary" ] || [ -z "$system_metrics_cli_binary" ] || [ -z "$network_metrics_cli_binary" ] || [ -z "$zfs_metrics_cli_binary" ] || [ -z "$file_writer_binary" ] || [ -z "$file_service_binary" ] || [ -z "$stream_service_binary" ] || [ -z "$web_gateway_binary" ] || [ -z "$moments_assets" ] || [ -z "$moments_model_images" ] || [ -z "$admin_panel_assets" ] || [ -z "$file_explorer_assets" ] || [ -z "$docker_manager_ui_assets" ] || [ -z "$zfs_manager_ui_assets" ] || [ -z "$users_manager_ui_assets" ] || [ -z "$security_tasks_ui_assets" ] || [ -z "$usbguard_ui_assets" ] || [ -z "$backup_restore_ui_assets" ] || [ -z "$automation_ui_assets" ] || [ -z "$resources_monitor_binary" ] || [ -z "$litenas_integrity_binary" ] || [ -z "$backup_restore_binary" ]; then
	tmp_dir="$(mktemp -d)"
	trap 'rm -rf "$tmp_dir"' EXIT

	if [ -z "$auth_service_binary" ]; then
		build_args=("--output=$tmp_dir/auth-service")
		"$ENTRYPOINT_DIR/build-auth-service-binary.sh" "${build_args[@]}"
		auth_service_binary="$tmp_dir/auth-service"
	fi
	if [ -z "$rbac_service_binary" ]; then
		build_args=("--output=$tmp_dir/rbac-service")
		"$ENTRYPOINT_DIR/build-rbac-service-binary.sh" "${build_args[@]}"
		rbac_service_binary="$tmp_dir/rbac-service"
	fi

	if [ -z "$system_logging_manager_binary" ]; then
		build_args=("--output=$tmp_dir/system-logging-manager")
		"$ENTRYPOINT_DIR/build-system-logging-manager-binary.sh" "${build_args[@]}"
		system_logging_manager_binary="$tmp_dir/system-logging-manager"
	fi

	if [ -z "$security_logging_manager_binary" ]; then
		build_args=("--output=$tmp_dir/security-logging-manager")
		"$ENTRYPOINT_DIR/build-security-logging-manager-binary.sh" "${build_args[@]}"
		security_logging_manager_binary="$tmp_dir/security-logging-manager"
	fi

	if [ -z "$system_email_notifier_binary" ]; then
		build_args=("--output=$tmp_dir/system-email-notifier")
		"$ENTRYPOINT_DIR/build-system-email-notifier-binary.sh" "${build_args[@]}"
		system_email_notifier_binary="$tmp_dir/system-email-notifier"
	fi

	if [ -z "$security_email_notifier_binary" ]; then
		build_args=("--output=$tmp_dir/security-email-notifier")
		"$ENTRYPOINT_DIR/build-security-email-notifier-binary.sh" "${build_args[@]}"
		security_email_notifier_binary="$tmp_dir/security-email-notifier"
	fi

	if [ -z "$network_metrics_binary" ]; then
		build_args=("--output=$tmp_dir/network-metrics")
		"$ENTRYPOINT_DIR/build-network-metrics-binary.sh" "${build_args[@]}"
		network_metrics_binary="$tmp_dir/network-metrics"
	fi
	if [ -z "$sensor_monitor_binary" ]; then
		build_args=("--output=$tmp_dir/sensor-monitor")
		"$ENTRYPOINT_DIR/build-sensor-monitor-binary.sh" "${build_args[@]}"
		sensor_monitor_binary="$tmp_dir/sensor-monitor"
	fi

	if [ -z "$process_metrics_binary" ]; then
		build_args=("--output=$tmp_dir/process-metrics")
		"$ENTRYPOINT_DIR/build-process-metrics-binary.sh" "${build_args[@]}"
		process_metrics_binary="$tmp_dir/process-metrics"
	fi
	if [ -z "$backup_restore_binary" ]; then
		"$ENTRYPOINT_DIR/build-backup-restore-binary.sh" --output="$tmp_dir/backup-restore"
		backup_restore_binary="$tmp_dir/backup-restore"
	fi

	if [ -z "$disk_metrics_binary" ]; then
		build_args=("--output=$tmp_dir/disk-metrics")
		"$ENTRYPOINT_DIR/build-disk-metrics-binary.sh" "${build_args[@]}"
		disk_metrics_binary="$tmp_dir/disk-metrics"
	fi

	if [ -z "$service_metrics_binary" ]; then
		build_args=("--output=$tmp_dir/service-metrics")
		"$ENTRYPOINT_DIR/build-service-metrics-binary.sh" "${build_args[@]}"
		service_metrics_binary="$tmp_dir/service-metrics"
	fi

	if [ -z "$system_metrics_binary" ]; then
		build_args=("--output=$tmp_dir/system-metrics")
		"$ENTRYPOINT_DIR/build-system-metrics-binary.sh" "${build_args[@]}"
		system_metrics_binary="$tmp_dir/system-metrics"
	fi

	if [ -z "$zfs_metrics_binary" ]; then
		build_args=("--output=$tmp_dir/zfs-metrics")
		"$ENTRYPOINT_DIR/build-zfs-metrics-binary.sh" "${build_args[@]}"
		zfs_metrics_binary="$tmp_dir/zfs-metrics"
	fi

	if [ -z "$system_logging_manager_cli_binary" ]; then
		build_args=("--output=$tmp_dir/system-logging-manager-cli")
		"$ENTRYPOINT_DIR/build-system-logging-manager-cli-binary.sh" "${build_args[@]}"
		system_logging_manager_cli_binary="$tmp_dir/system-logging-manager-cli"
	fi

	if [ -z "$security_logging_manager_cli_binary" ]; then
		build_args=("--output=$tmp_dir/security-logging-manager-cli")
		"$ENTRYPOINT_DIR/build-security-logging-manager-cli-binary.sh" "${build_args[@]}"
		security_logging_manager_cli_binary="$tmp_dir/security-logging-manager-cli"
	fi

	if [ -z "$system_metrics_cli_binary" ]; then
		build_args=("--output=$tmp_dir/system-metrics-cli")
		"$ENTRYPOINT_DIR/build-system-metrics-cli-binary.sh" "${build_args[@]}"
		system_metrics_cli_binary="$tmp_dir/system-metrics-cli"
	fi

	if [ -z "$network_metrics_cli_binary" ]; then
		build_args=("--output=$tmp_dir/network-metrics-cli")
		"$ENTRYPOINT_DIR/build-network-metrics-cli-binary.sh" "${build_args[@]}"
		network_metrics_cli_binary="$tmp_dir/network-metrics-cli"
	fi

	if [ -z "$zfs_metrics_cli_binary" ]; then
		build_args=("--output=$tmp_dir/zfs-metrics-cli")
		"$ENTRYPOINT_DIR/build-zfs-metrics-cli-binary.sh" "${build_args[@]}"
		zfs_metrics_cli_binary="$tmp_dir/zfs-metrics-cli"
	fi

	if [ -z "$file_writer_binary" ]; then
		build_args=("--output=$tmp_dir/lite-nas-file-writer")
		"$ENTRYPOINT_DIR/build-file-writer-binary.sh" "${build_args[@]}"
		file_writer_binary="$tmp_dir/lite-nas-file-writer"
	fi

	if [ -z "$file_service_binary" ]; then
		build_args=("--output=$tmp_dir/file-service")
		"$ENTRYPOINT_DIR/build-file-service-binary.sh" "${build_args[@]}"
		file_service_binary="$tmp_dir/file-service"
	fi
	if [ -z "$stream_service_binary" ]; then
		"$ENTRYPOINT_DIR/build-stream-service-binary.sh" --output="$tmp_dir/stream-service"
		stream_service_binary="$tmp_dir/stream-service"
	fi

	if [ -z "$web_gateway_binary" ]; then
		build_args=("--output=$tmp_dir/web-gateway")
		"$ENTRYPOINT_DIR/build-web-gateway-binary.sh" "${build_args[@]}"
		web_gateway_binary="$tmp_dir/web-gateway"
	fi
	if [ -z "$moments_assets" ]; then
		"$ENTRYPOINT_DIR/build-moments.sh" --output-dir="$tmp_dir/moments-assets"
		moments_assets="$tmp_dir/moments-assets"
	fi
	if [ -z "$moments_model_images" ]; then
		model_images_dir="$tmp_dir/moments-model-images"
		package_version="${LITE_NAS_PACKAGE_VERSION:-$(packageVersion.localAlpha)}"
		"$ENTRYPOINT_DIR/build-moments-model-images.sh" --package-arch="$(go env GOARCH)" --version="$package_version" --output-dir="$model_images_dir"
		moments_model_images="$model_images_dir/moments-model-images-$(go env GOARCH).tar.zst"
	fi
	package_version="${LITE_NAS_PACKAGE_VERSION:-${package_version:-$(packageVersion.localAlpha)}}"
	moments_api_image_tag="$(moments.imageTag "$package_version" api)"
	moments_processor_image_tag="$(moments.imageTag "$package_version" media-processor)"
	moments_captions_image_tag="$(moments.imageTag "$package_version" captions)"
	moments_vectors_image_tag="$(moments.imageTag "$package_version" vectors)"
	moments_translate_image_tag="$(moments.imageTag "$package_version" translate)"

	if [ -z "$admin_panel_assets" ]; then
		"$ENTRYPOINT_DIR/build-admin-panel.sh" --output-dir="$tmp_dir/admin-panel-assets"
		admin_panel_assets="$tmp_dir/admin-panel-assets"
	fi
	if [ -z "$file_explorer_assets" ]; then
		"$ENTRYPOINT_DIR/build-file-explorer.sh" --output-dir="$tmp_dir/file-explorer-assets"
		file_explorer_assets="$tmp_dir/file-explorer-assets"
	fi
	if [ -z "$docker_manager_ui_assets" ]; then
		"$ENTRYPOINT_DIR/build-docker-manager-ui.sh" --output-dir="$tmp_dir/docker-manager-ui-assets"
		docker_manager_ui_assets="$tmp_dir/docker-manager-ui-assets"
	fi
	if [ -z "$zfs_manager_ui_assets" ]; then
		"$ENTRYPOINT_DIR/build-zfs-manager-ui.sh" --output-dir="$tmp_dir/zfs-manager-ui-assets"
		zfs_manager_ui_assets="$tmp_dir/zfs-manager-ui-assets"
	fi

	if [ -z "$users_manager_ui_assets" ]; then
		"$ENTRYPOINT_DIR/build-users-manager-ui.sh" --output-dir="$tmp_dir/users-manager-ui-assets"
		users_manager_ui_assets="$tmp_dir/users-manager-ui-assets"
	fi

	if [ -z "$security_tasks_ui_assets" ]; then
		"$ENTRYPOINT_DIR/build-security-tasks-ui.sh" --output-dir="$tmp_dir/security-tasks-ui-assets"
		security_tasks_ui_assets="$tmp_dir/security-tasks-ui-assets"
	fi
	if [ -z "$usbguard_ui_assets" ]; then
		"$ENTRYPOINT_DIR/build-usbguard-ui.sh" --output-dir="$tmp_dir/usbguard-ui-assets"
		usbguard_ui_assets="$tmp_dir/usbguard-ui-assets"
	fi
	if [ -z "$backup_restore_ui_assets" ]; then
		"$ENTRYPOINT_DIR/build-backup-restore-ui.sh" --output-dir="$tmp_dir/backup-restore-ui-assets"
		backup_restore_ui_assets="$tmp_dir/backup-restore-ui-assets"
	fi
	if [ -z "$automation_ui_assets" ]; then
		"$ENTRYPOINT_DIR/build-automation-ui.sh" --output-dir="$tmp_dir/automation-ui-assets"
		automation_ui_assets="$tmp_dir/automation-ui-assets"
	fi

	if [ -z "$resources_monitor_binary" ]; then
		build_args=("--output=$tmp_dir/resources-monitor")
		"$ENTRYPOINT_DIR/build-resources-monitor-binary.sh" "${build_args[@]}"
		resources_monitor_binary="$tmp_dir/resources-monitor"
	fi

	if [ -z "$litenas_integrity_binary" ]; then
		build_args=("--output=$tmp_dir/litenas-integrity")
		"$ENTRYPOINT_DIR/build-litenas-integrity-binary.sh" "${build_args[@]}"
		litenas_integrity_binary="$tmp_dir/litenas-integrity"
	fi
fi

if [ -z "$tmp_dir" ]; then
	tmp_dir="$(mktemp -d)"
	trap 'rm -rf "$tmp_dir"' EXIT
fi

network_management_artifacts="$tmp_dir/network-management"
"$ENTRYPOINT_DIR/build-network-management.sh" "$network_management_artifacts"

if [ -z "$mount_monitor_binary" ]; then
	"$ENTRYPOINT_DIR/build-mount-monitor-binary.sh" "--output=$tmp_dir/mount-monitor"
	mount_monitor_binary="$tmp_dir/mount-monitor"
fi
if [ -z "$antivirus_binary" ]; then
	"$ENTRYPOINT_DIR/build-antivirus-binary.sh" "--output=$tmp_dir/antivirus"
	antivirus_binary="$tmp_dir/antivirus"
fi
if [ -z "$system_service_monitor_binary" ]; then
	"$ENTRYPOINT_DIR/build-system-service-monitor-binary.sh" "--output=$tmp_dir/system-service-monitor"
	system_service_monitor_binary="$tmp_dir/system-service-monitor"
fi
if [ -z "$service_watchdog_binary" ]; then
	"$ENTRYPOINT_DIR/build-service-watchdog-binary.sh" "--output=$tmp_dir/service-watchdog"
	service_watchdog_binary="$tmp_dir/service-watchdog"
fi
if [ -z "$services_manager_binary" ]; then
	"$ENTRYPOINT_DIR/build-services-manager-binary.sh" "--output=$tmp_dir/services-manager"
	services_manager_binary="$tmp_dir/services-manager"
fi
if [ -z "$docker_manager_binary" ]; then
	"$ENTRYPOINT_DIR/build-docker-manager-binary.sh" "--output=$tmp_dir/docker-manager"
	docker_manager_binary="$tmp_dir/docker-manager"
fi
if [ -z "$zfs_manager_binary" ]; then
	"$ENTRYPOINT_DIR/build-zfs-manager-binary.sh" "--output=$tmp_dir/zfs-manager"
	zfs_manager_binary="$tmp_dir/zfs-manager"
fi
if [ -z "$users_manager_binary" ]; then
	"$ENTRYPOINT_DIR/build-users-manager-binary.sh" "--output=$tmp_dir/users-manager"
	users_manager_binary="$tmp_dir/users-manager"
fi
if [ -z "$session_manager_binary" ]; then
	"$ENTRYPOINT_DIR/build-session-manager-binary.sh" "--output=$tmp_dir/session-manager"
	session_manager_binary="$tmp_dir/session-manager"
fi
if [ -z "$journal_manager_binary" ]; then
	"$ENTRYPOINT_DIR/build-journal-manager-binary.sh" "--output=$tmp_dir/journal-manager"
	journal_manager_binary="$tmp_dir/journal-manager"
fi
if [ -z "$usb_manager_binary" ]; then
	"$ENTRYPOINT_DIR/build-usb-manager-binary.sh" "--output=$tmp_dir/usb-manager"
	usb_manager_binary="$tmp_dir/usb-manager"
fi
if [ -z "$log_analysis_binary" ]; then
	"$ENTRYPOINT_DIR/build-log-analysis-binary.sh" "--output=$tmp_dir/log-analysis"
	log_analysis_binary="$tmp_dir/log-analysis"
fi
if [ -z "${network_security_binary:-}" ]; then
	"$ENTRYPOINT_DIR/build-network-security-binary.sh" "--output=$tmp_dir/network-security"
	network_security_binary="$tmp_dir/network-security"
fi
if [ -z "$security_automation_binary" ]; then
	"$ENTRYPOINT_DIR/build-security-automation-binary.sh" "--output=$tmp_dir/security-automation"
	security_automation_binary="$tmp_dir/security-automation"
fi
if [ -z "$operational_safety_automation_binary" ]; then
	"$ENTRYPOINT_DIR/build-operational-safety-automation-binary.sh" "--output=$tmp_dir/operational-safety-automation"
	operational_safety_automation_binary="$tmp_dir/operational-safety-automation"
fi
if [ -z "$security_automation_cli_binary" ]; then
	"$ENTRYPOINT_DIR/build-security-automation-cli-binary.sh" "--output=$tmp_dir/security-automation-cli"
	security_automation_cli_binary="$tmp_dir/security-automation-cli"
fi

if [ "$deploy_sharing" = 1 ] && [ -z "$sharing_artifacts" ]; then
	sharing_artifacts="$tmp_dir"
	"$ENTRYPOINT_DIR/build-share-managers.sh" --output-dir="$sharing_artifacts/share-managers"
fi

if [ "$should_bootstrap" -eq 1 ]; then
	log.pushTask "Preparing shared LiteNAS infrastructure"
	deploy.liteNAS.bootstrap "$manage_nats_config"
	log.popTask
else
	log.info "Skipping shared LiteNAS bootstrap."
fi

deploy.liteNAS.installPasswordRotator

# The hook must also be available when --skip-bootstrap omits config deployment.
install -D -o root -g root -m 0644 \
	"$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-before-startup.service" \
	/etc/systemd/system/lite-nas-before-startup.service
if [ ! -e /etc/lite-nas/before-startup.sh ]; then
	install -D -o root -g root -m 0700 \
		"$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/before-startup.sh" \
		/etc/lite-nas/before-startup.sh
fi
chown root:root /etc/lite-nas/before-startup.sh
chmod 0700 /etc/lite-nas/before-startup.sh

if [ "$should_start" = "1" ] && deploy.hasUsableSystemd; then
	systemctl daemon-reload
	systemctl enable --now lite-nas-before-startup.service
	if [ "$should_bootstrap" -eq 1 ]; then
		deploy.enableAndRefreshService zfs-arc-limits.service
		deploy.enableAndRefreshService lite-nas-zram-manager.service
	fi
fi

log.pushTask "Preparing missing local system-test users"
"$ENTRYPOINT_DIR/ci/prepare-system-test-users.sh" --missing-only
"$ENTRYPOINT_DIR/ci/prepare-system-test-sudo-user.sh" --missing-only
log.popTask

log.pushTask "Deploying auth-service"
deploy.authService.deploy "$auth_service_binary" "$should_start"
log.popTask

log.pushTask "Deploying rbac-service"
deploy.rbacService.deploy "$rbac_service_binary" "$should_start"
log.popTask

log.pushTask "Deploying system-logging-manager service"
deploy.systemLoggingManager.deploy "$system_logging_manager_binary" "$should_start"
log.popTask

log.pushTask "Deploying security-logging-manager service"
deploy.securityLoggingManager.deploy "$security_logging_manager_binary" "$should_start"
log.popTask

log.pushTask "Deploying system-email-notifier service"
deploy.systemEmailNotifier.deploy "$system_email_notifier_binary" "$should_start"
log.popTask

log.pushTask "Deploying security-email-notifier service"
deploy.securityEmailNotifier.deploy "$security_email_notifier_binary" "$should_start"
log.popTask

log.pushTask "Deploying network-metrics service"
deploy.networkMetrics.deploy "$network_metrics_binary" "$should_start"
log.popTask

log.pushTask "Deploying sensor-monitor service"
deploy.sensorMonitor.deploy "$sensor_monitor_binary" "$should_start"
log.popTask

log.pushTask "Deploying process-metrics service"
deploy.processMetrics.deploy "$process_metrics_binary" "$should_start"
log.popTask

log.pushTask "Deploying backup-restore service"
deploy.backupRestore.deploy "$backup_restore_binary" "$should_start"
log.popTask

log.pushTask "Deploying disk-metrics service"
deploy.diskMetrics.deploy "$disk_metrics_binary" "$should_start"
log.popTask

log.pushTask "Deploying service-metrics service"
deploy.systemdManagementServices.deploy "service-metrics" "$service_metrics_binary" "$should_start"
log.popTask

log.pushTask "Deploying system-metrics service"
deploy.systemMetrics.deploy "$system_metrics_binary" "$should_start"
log.popTask

log.pushTask "Deploying zfs-metrics service"
deploy.zfsMetrics.deploy "$zfs_metrics_binary" "$should_start"
log.popTask

log.pushTask "Configuring File Explorer static app"
deploy.fileExplorer.deploy "$file_explorer_assets"
log.popTask

log.pushTask "Configuring Docker Manager static app"
deploy.dockerManagerUI.deploy "$docker_manager_ui_assets"
log.popTask

log.pushTask "Configuring Networking static app"
deploy.networkManagement.installUI "$network_management_artifacts/ui"
log.popTask

log.pushTask "Configuring ZFS Manager static app"
deploy.zfsManagerUI.deploy "$zfs_manager_ui_assets"
log.popTask

log.pushTask "Configuring Users Manager static app"
deploy.usersManagerUI.deploy "$users_manager_ui_assets"
log.popTask

log.pushTask "Configuring Security Tasks static app"
deploy.securityTasksUI.deploy "$security_tasks_ui_assets"
log.popTask

log.pushTask "Configuring USBGuard static app"
deploy.usbguardUI.deploy "$usbguard_ui_assets"
deploy.backupRestoreUI.deploy "$backup_restore_ui_assets"
deploy.automationUI.deploy "$automation_ui_assets"
log.popTask

log.pushTask "Deploying web-gateway service"
export LITE_NAS_WEB_GATEWAY_ASSETS_SOURCE="$admin_panel_assets"
deploy.webGateway.deploy "$web_gateway_binary" "$should_start"
log.popTask

log.pushTask "Deploying Moments service and frontend"
deploy.moments.deploy "$moments_assets" "$should_start" "$moments_model_images" \
	"$moments_api_image_tag" "$moments_processor_image_tag" "$moments_captions_image_tag" \
	"$moments_vectors_image_tag" "$moments_translate_image_tag"
log.popTask

log.pushTask "Deploying system-logging-manager-cli app"
deploy.systemLoggingManagerCLI.deploy "$system_logging_manager_cli_binary"
log.popTask

log.pushTask "Deploying security-logging-manager-cli app"
deploy.securityLoggingManagerCLI.deploy "$security_logging_manager_cli_binary"
log.popTask

log.pushTask "Deploying system-metrics-cli app"
deploy.systemMetricsCLI.deploy "$system_metrics_cli_binary"
log.popTask

log.pushTask "Deploying network-metrics-cli app"
deploy.networkMetricsCLI.deploy "$network_metrics_cli_binary"
log.popTask

log.pushTask "Deploying zfs-metrics-cli app"
deploy.zfsMetricsCLI.deploy "$zfs_metrics_cli_binary"
log.popTask

log.pushTask "Deploying file-service"
deploy.fileService.deploy "$file_service_binary" "$should_start" "" "$file_writer_binary"
log.popTask

log.pushTask "Deploying stream-service"
deploy.streamService.deploy "$stream_service_binary" "$should_start"
log.popTask

log.pushTask "Deploying resources-monitor service"
deploy.resourcesMonitor.deploy "$resources_monitor_binary" "$should_start"
log.popTask

log.pushTask "Deploying litenas-integrity service"
deploy.liteNASIntegrity.deploy "$litenas_integrity_binary" "$should_start"
log.popTask

log.pushTask "Deploying mount-monitor service"
deploy.systemdManagementServices.deploy "mount-monitor" "$mount_monitor_binary" "$should_start"
log.popTask

log.pushTask "Deploying antivirus service"
deploy.securityMonitor.deploy "antivirus" "$antivirus_binary" "$should_start"
log.popTask

log.pushTask "Deploying system-service-monitor service"
deploy.systemdManagementServices.deploy "system-service-monitor" "$system_service_monitor_binary" "$should_start"
log.popTask

log.pushTask "Deploying services-manager service"
deploy.systemdManagementServices.deploy "services-manager" "$services_manager_binary" "$should_start"
log.popTask

log.pushTask "Deploying docker-manager service"
deploy.dockerManager.deploy "$docker_manager_binary" "$should_start"
log.popTask

log.pushTask "Deploying zfs-manager service"
deploy.zfsManager.deploy "$zfs_manager_binary" "$should_start"
log.popTask

log.pushTask "Deploying users-manager service"
deploy.usersManager.deploy "$users_manager_binary" "$should_start"
log.popTask

log.pushTask "Deploying session-manager service"
deploy.systemdManagementServices.deploy "session-manager" "$session_manager_binary" "$should_start"
log.popTask

log.pushTask "Deploying journal-manager service"
deploy.journalManager.deploy "$journal_manager_binary" "$should_start"
log.popTask

log.pushTask "Deploying usb-manager service"
deploy.usbManager.deploy "$usb_manager_binary" "$should_start"
log.popTask

log.pushTask "Deploying log-analysis service"
deploy.securityMonitor.deploy "log-analysis" "$log_analysis_binary" "$should_start"
log.popTask

log.pushTask "Deploying network and firewall managers"
deploy.networkManagement.installServices "$network_management_artifacts/network-managers"
if [ "$should_start" = 1 ]; then
	deploy.networkManagement.startServices
fi
log.popTask

log.pushTask "Deploying network-security service"
deploy.securityMonitor.deploy "network-security" "$network_security_binary" "$should_start"
log.popTask

log.pushTask "Deploying security-automation service"
deploy.securityMonitor.deploy "security-automation" "$security_automation_binary" "$should_start"
log.popTask

log.pushTask "Deploying operational-safety-automation service"
deploy.securityMonitor.deploy "operational-safety-automation" "$operational_safety_automation_binary" "$should_start"
log.popTask

log.pushTask "Deploying security-automation CLI"
deploy.securityAutomationCLI.deploy "$security_automation_cli_binary"
log.popTask

log.pushTask "Deploying service-watchdog service"
deploy.systemdManagementServices.deploy "service-watchdog" "$service_watchdog_binary" "$should_start"
log.popTask

log.pushTask "Normalizing deployed LiteNAS permissions"
deploy.normalizeEtcPermissions /etc
log.popTask

if [ "$deploy_sharing" = 1 ]; then
	sharing_flags=(--artifacts "$sharing_artifacts")
	if [ "$initialize_sharing" = 1 ]; then
		sharing_flags+=(--init-sharing)
	else
		sharing_flags+=(--samba-root "$samba_root" --nfs-root "$nfs_root")
	fi
	if [ "$should_start" = 0 ]; then sharing_flags+=(--no-start); fi
	log.pushTask "Deploying Samba and NFS sharing"
	"$ENTRYPOINT_DIR/deploy-share-managers.sh" "${sharing_flags[@]}"
	log.popTask
else
	log.info "Sharing deployment skipped. Use --init-sharing for a fresh local setup or specify both share roots."
fi

if deploy.hasUsableSystemd; then
	tunnel_flags=()
	if [ "$should_start" = 0 ]; then tunnel_flags+=(--no-restart); fi
	deploy.liteNAS.deployOptionalTunnels "${tunnel_flags[@]}"
fi

log.pushTask "Installing and applying the configured performance profile"
bash "$ENTRYPOINT_DIR/deploy/performance-profiles.sh"
profile_flags=(--configured)
if [ "$should_start" = 0 ]; then profile_flags+=(--no-restart); fi
/usr/sbin/set-lite-nas-performance-profile "${profile_flags[@]}"
log.popTask

log.info "LiteNAS local deployment completed."
