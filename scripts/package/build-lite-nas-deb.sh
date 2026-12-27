#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../helpers/admin-panel-assets.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../helpers/moments-image.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/../config/version.conf"

cd "$LITE_NAS_REPO_ROOT"

package_name="lite-nas"
package_version="${LITE_NAS_PACKAGE_VERSION:-}"
should_bump_local_build_counter=0
auth_service_binary_path=""
rbac_service_binary_path=""
system_logging_manager_binary_path=""
security_logging_manager_binary_path=""
system_email_notifier_binary_path=""
security_email_notifier_binary_path=""
network_metrics_binary_path=""
sensor_monitor_binary_path=""
process_metrics_binary_path=""
disk_metrics_binary_path=""
service_metrics_binary_path=""
system_metrics_binary_path=""
zfs_metrics_binary_path=""
system_logging_manager_cli_binary_path=""
security_logging_manager_cli_binary_path=""
system_metrics_cli_binary_path=""
network_metrics_cli_binary_path=""
zfs_metrics_cli_binary_path=""
file_writer_binary_path=""
file_service_binary_path=""
stream_service_binary_path=""
web_gateway_binary_path=""
backup_restore_binary_path=""
backup_restore_cli_binary_path=""
moments_assets_path=""
moments_model_images_path=""
resources_monitor_binary_path=""
litenas_integrity_binary_path=""
mount_monitor_binary_path=""
antivirus_binary_path=""
system_service_monitor_binary_path=""
service_watchdog_binary_path=""
services_manager_binary_path=""
docker_manager_binary_path=""
zfs_manager_binary_path=""
users_manager_binary_path=""
docker_manager_image_archive_path=""
zfs_manager_image_archive_path=""
zfs_metrics_image_archive_path=""
antivirus_image_archive_path=""
session_manager_binary_path=""
journal_manager_binary_path=""
usb_manager_binary_path=""
log_analysis_binary_path=""
file_service_image_archive_path=""
stream_service_image_archive_path=""
security_automation_binary_path=""
operational_safety_automation_binary_path=""
security_automation_cli_binary_path=""
admin_panel_assets_path=""
file_explorer_assets_path=""
docker_manager_ui_assets_path=""
zfs_manager_ui_assets_path=""
users_manager_ui_assets_path=""
output_dir="$LITE_NAS_REPO_ROOT/.build/packages"
package_template_dir="$LITE_NAS_REPO_ROOT/packaging/debian/$package_name"
package_root=""

usage() {
	cat <<'MSG'
Usage: scripts/package/build-lite-nas-deb.sh [options]

Options:
  --version=VERSION                  Debian package version. Defaults to LITE_NAS_PACKAGE_VERSION or the current local alpha version from scripts/config/package-build-counter.txt.
  --auth-service-binary=PATH         Use an existing auth-service binary.
  --rbac-service-binary=PATH         Use an existing rbac-service binary.
  --system-logging-manager-binary=PATH
                                     Use an existing system-logging-manager binary.
  --security-logging-manager-binary=PATH
                                     Use an existing security-logging-manager binary.
  --system-email-notifier-binary=PATH
                                     Use an existing system-email-notifier binary.
  --security-email-notifier-binary=PATH
                                     Use an existing security-email-notifier binary.
  --network-metrics-binary=PATH      Use an existing network-metrics binary.
  --sensor-monitor-binary=PATH       Use an existing sensor-monitor binary.
  --process-metrics-binary=PATH      Use an existing process-metrics binary.
  --disk-metrics-binary=PATH         Use an existing disk-metrics binary.
  --service-metrics-binary=PATH      Use an existing service-metrics binary.
  --system-metrics-binary=PATH       Use an existing system-metrics binary.
  --zfs-metrics-binary=PATH          Use an existing zfs-metrics binary.
  --system-logging-manager-cli-binary=PATH
                                     Use an existing system-logging-manager-cli binary.
  --security-logging-manager-cli-binary=PATH
                                     Use an existing security-logging-manager-cli binary.
  --system-metrics-cli-binary=PATH   Use an existing system-metrics-cli binary.
  --network-metrics-cli-binary=PATH  Use an existing network-metrics-cli binary.
  --zfs-metrics-cli-binary=PATH      Use an existing zfs-metrics-cli binary.
  --file-writer-binary=PATH          Use an existing lite-nas-file-writer binary.
  --file-service-binary=PATH         Use an existing file-service binary.
  --stream-service-binary=PATH       Use an existing stream-service binary.
  --web-gateway-binary=PATH          Use an existing web-gateway binary.
  --backup-restore-binary=PATH       Use an existing backup-restore binary.
  --backup-restore-cli-binary=PATH   Use an existing backup-restore-cli binary.
  --moments-assets=PATH              Use an existing Moments Vite build output.
  --moments-model-images=PATH        Use the architecture-specific compressed Moments service image archive.
  --resources-monitor-binary=PATH    Use an existing resources-monitor binary.
  --litenas-integrity-binary=PATH    Use an existing litenas-integrity binary.
  --mount-monitor-binary=PATH  Use an existing mount-monitor binary.
  --antivirus-binary=PATH  Use an existing antivirus binary.
  --system-service-monitor-binary=PATH  Use an existing system-service-monitor binary.
  --service-watchdog-binary=PATH  Use an existing service-watchdog binary.
  --services-manager-binary=PATH  Use an existing services-manager binary.
  --docker-manager-binary=PATH    Use an existing docker-manager binary.
  --zfs-manager-binary=PATH       Use an existing zfs-manager binary.
  --users-manager-binary=PATH     Use an existing users-manager binary.
  --users-manager-ui-assets=PATH  Use existing Users Manager Vite build output.
  --session-manager-binary=PATH  Use an existing session-manager binary.
  --journal-manager-binary=PATH  Use an existing journal-manager binary.
  --usb-manager-binary=PATH  Use an existing usb-manager binary.
  --log-analysis-binary=PATH  Use an existing log-analysis binary.
  --network-security-binary=PATH  Use an existing network-security binary.
  --security-automation-binary=PATH Use an existing security-automation binary.
  --operational-safety-automation-binary=PATH Use an existing operational-safety-automation binary.
  --security-automation-cli-binary=PATH Use an existing security-automation CLI binary.
  --admin-panel-assets=PATH          Use an existing admin-panel Vite build output directory.
  --file-explorer-assets=PATH        Include File Explorer Vite assets in this package.
  --docker-manager-ui-assets=PATH    Include Docker Manager Vite assets in this package.
  --zfs-manager-ui-assets=PATH       Include ZFS Manager Vite assets in this package.
  --output-dir=PATH                  Directory where the package and build root will be written.
  -h, --help                         Show this help.
MSG
}

args.parse "$@"
if ! args.assertKnown version auth-service-binary rbac-service-binary system-logging-manager-binary security-logging-manager-binary system-email-notifier-binary security-email-notifier-binary network-metrics-binary sensor-monitor-binary process-metrics-binary disk-metrics-binary service-metrics-binary system-metrics-binary zfs-metrics-binary system-logging-manager-cli-binary security-logging-manager-cli-binary system-metrics-cli-binary network-metrics-cli-binary zfs-metrics-cli-binary file-writer-binary file-service-binary stream-service-binary web-gateway-binary backup-restore-binary backup-restore-cli-binary moments-assets moments-model-images resources-monitor-binary litenas-integrity-binary mount-monitor-binary antivirus-binary system-service-monitor-binary service-watchdog-binary services-manager-binary docker-manager-binary zfs-manager-binary users-manager-binary session-manager-binary journal-manager-binary usb-manager-binary log-analysis-binary network-security-binary security-automation-binary operational-safety-automation-binary security-automation-cli-binary admin-panel-assets file-explorer-assets docker-manager-ui-assets zfs-manager-ui-assets users-manager-ui-assets output-dir help h; then
	log.error "Unknown option: --$(args.unknownKeys version auth-service-binary rbac-service-binary system-logging-manager-binary security-logging-manager-binary system-email-notifier-binary security-email-notifier-binary network-metrics-binary sensor-monitor-binary process-metrics-binary disk-metrics-binary service-metrics-binary system-metrics-binary zfs-metrics-binary system-logging-manager-cli-binary security-logging-manager-cli-binary system-metrics-cli-binary network-metrics-cli-binary zfs-metrics-cli-binary file-writer-binary file-service-binary stream-service-binary web-gateway-binary backup-restore-binary backup-restore-cli-binary moments-assets moments-model-images resources-monitor-binary litenas-integrity-binary mount-monitor-binary antivirus-binary system-service-monitor-binary service-watchdog-binary services-manager-binary docker-manager-binary zfs-manager-binary users-manager-binary session-manager-binary journal-manager-binary usb-manager-binary log-analysis-binary network-security-binary security-automation-binary operational-safety-automation-binary security-automation-cli-binary admin-panel-assets file-explorer-assets docker-manager-ui-assets zfs-manager-ui-assets users-manager-ui-assets output-dir help h | head -n 1)"
	usage >&2
	exit 64
fi
if args.has h || args.has help; then
	usage
	exit 0
fi
if args.has version && ! package_version="$(args.require_arg version)"; then
	log.error "Missing value for --version"
	usage >&2
	exit 64
fi
if args.has auth-service-binary && ! auth_service_binary_path="$(args.require_arg auth-service-binary)"; then
	log.error "Missing value for --auth-service-binary"
	usage >&2
	exit 64
fi
if args.has rbac-service-binary && ! rbac_service_binary_path="$(args.require_arg rbac-service-binary)"; then
	log.error "Missing value for --rbac-service-binary"
	usage >&2
	exit 64
fi
if args.has system-logging-manager-binary && ! system_logging_manager_binary_path="$(args.require_arg system-logging-manager-binary)"; then
	log.error "Missing value for --system-logging-manager-binary"
	usage >&2
	exit 64
fi
if args.has security-logging-manager-binary && ! security_logging_manager_binary_path="$(args.require_arg security-logging-manager-binary)"; then
	log.error "Missing value for --security-logging-manager-binary"
	usage >&2
	exit 64
fi
if args.has system-email-notifier-binary && ! system_email_notifier_binary_path="$(args.require_arg system-email-notifier-binary)"; then
	log.error "Missing value for --system-email-notifier-binary"
	usage >&2
	exit 64
fi
if args.has security-email-notifier-binary && ! security_email_notifier_binary_path="$(args.require_arg security-email-notifier-binary)"; then
	log.error "Missing value for --security-email-notifier-binary"
	usage >&2
	exit 64
fi
if args.has network-metrics-binary && ! network_metrics_binary_path="$(args.require_arg network-metrics-binary)"; then
	log.error "Missing value for --network-metrics-binary"
	usage >&2
	exit 64
fi
if args.has sensor-monitor-binary && ! sensor_monitor_binary_path="$(args.require_arg sensor-monitor-binary)"; then
	log.error "Missing value for --sensor-monitor-binary"
	usage >&2
	exit 64
fi
if args.has process-metrics-binary && ! process_metrics_binary_path="$(args.require_arg process-metrics-binary)"; then
	log.error "Missing value for --process-metrics-binary"
	usage >&2
	exit 64
fi
if args.has disk-metrics-binary && ! disk_metrics_binary_path="$(args.require_arg disk-metrics-binary)"; then
	log.error "Missing value for --disk-metrics-binary"
	usage >&2
	exit 64
fi
if args.has service-metrics-binary && ! service_metrics_binary_path="$(args.require_arg service-metrics-binary)"; then
	log.error "Missing value for --service-metrics-binary"
	usage >&2
	exit 64
fi
if args.has system-metrics-binary && ! system_metrics_binary_path="$(args.require_arg system-metrics-binary)"; then
	log.error "Missing value for --system-metrics-binary"
	usage >&2
	exit 64
fi
if args.has zfs-metrics-binary && ! zfs_metrics_binary_path="$(args.require_arg zfs-metrics-binary)"; then
	log.error "Missing value for --zfs-metrics-binary"
	usage >&2
	exit 64
fi
if args.has system-logging-manager-cli-binary && ! system_logging_manager_cli_binary_path="$(args.require_arg system-logging-manager-cli-binary)"; then
	log.error "Missing value for --system-logging-manager-cli-binary"
	usage >&2
	exit 64
fi
if args.has security-logging-manager-cli-binary && ! security_logging_manager_cli_binary_path="$(args.require_arg security-logging-manager-cli-binary)"; then
	log.error "Missing value for --security-logging-manager-cli-binary"
	usage >&2
	exit 64
fi
if args.has system-metrics-cli-binary && ! system_metrics_cli_binary_path="$(args.require_arg system-metrics-cli-binary)"; then
	log.error "Missing value for --system-metrics-cli-binary"
	usage >&2
	exit 64
fi
if args.has network-metrics-cli-binary && ! network_metrics_cli_binary_path="$(args.require_arg network-metrics-cli-binary)"; then
	log.error "Missing value for --network-metrics-cli-binary"
	usage >&2
	exit 64
fi
if args.has zfs-metrics-cli-binary && ! zfs_metrics_cli_binary_path="$(args.require_arg zfs-metrics-cli-binary)"; then
	log.error "Missing value for --zfs-metrics-cli-binary"
	usage >&2
	exit 64
fi
if args.has file-writer-binary && ! file_writer_binary_path="$(args.require_arg file-writer-binary)"; then
	log.error "Missing value for --file-writer-binary"
	usage >&2
	exit 64
fi
if args.has file-service-binary && ! file_service_binary_path="$(args.require_arg file-service-binary)"; then
	log.error "Missing value for --file-service-binary"
	usage >&2
	exit 64
fi
if args.has stream-service-binary && ! stream_service_binary_path="$(args.require_arg stream-service-binary)"; then
	log.error "Missing value for --stream-service-binary"
	exit 2
fi
if args.has web-gateway-binary && ! web_gateway_binary_path="$(args.require_arg web-gateway-binary)"; then
	log.error "Missing value for --web-gateway-binary"
	usage >&2
	exit 64
fi
if args.has backup-restore-binary && ! backup_restore_binary_path="$(args.require_arg backup-restore-binary)"; then
	log.error "Missing value for --backup-restore-binary"
	exit 64
fi
if args.has backup-restore-cli-binary && ! backup_restore_cli_binary_path="$(args.require_arg backup-restore-cli-binary)"; then
	log.error "Missing value for --backup-restore-cli-binary"
	exit 64
fi
if args.has moments-assets && ! moments_assets_path="$(args.require_arg moments-assets)"; then
	log.error "Missing value for --moments-assets"
	usage >&2
	exit 64
fi
if args.has moments-model-images && ! moments_model_images_path="$(args.require_arg moments-model-images)"; then
	log.error "Missing value for --moments-model-images"
	usage >&2
	exit 64
fi
if args.has resources-monitor-binary && ! resources_monitor_binary_path="$(args.require_arg resources-monitor-binary)"; then
	log.error "Missing value for --resources-monitor-binary"
	usage >&2
	exit 64
fi
if args.has mount-monitor-binary && ! mount_monitor_binary_path="$(args.require_arg mount-monitor-binary)"; then
	log.error "Missing value for --mount-monitor-binary"
	exit 64
fi
if args.has antivirus-binary && ! antivirus_binary_path="$(args.require_arg antivirus-binary)"; then
	log.error "Missing value for --antivirus-binary"
	exit 64
fi
if args.has system-service-monitor-binary && ! system_service_monitor_binary_path="$(args.require_arg system-service-monitor-binary)"; then
	log.error "Missing value for --system-service-monitor-binary"
	exit 64
fi
if args.has service-watchdog-binary && ! service_watchdog_binary_path="$(args.require_arg service-watchdog-binary)"; then
	log.error "Missing value for --service-watchdog-binary"
	exit 64
fi
if args.has services-manager-binary && ! services_manager_binary_path="$(args.require_arg services-manager-binary)"; then
	log.error "Missing value for --services-manager-binary"
	exit 64
fi
if args.has docker-manager-binary && ! docker_manager_binary_path="$(args.require_arg docker-manager-binary)"; then
	log.error "Missing value for --docker-manager-binary"
	exit 64
fi
if args.has zfs-manager-binary && ! zfs_manager_binary_path="$(args.require_arg zfs-manager-binary)"; then
	log.error "Missing value for --zfs-manager-binary"
	exit 64
fi
if args.has users-manager-binary && ! users_manager_binary_path="$(args.require_arg users-manager-binary)"; then
	log.error "Missing value for --users-manager-binary"
	exit 64
fi
if args.has session-manager-binary && ! session_manager_binary_path="$(args.require_arg session-manager-binary)"; then
	log.error "Missing value for --session-manager-binary"
	exit 64
fi
if args.has journal-manager-binary && ! journal_manager_binary_path="$(args.require_arg journal-manager-binary)"; then
	log.error "Missing value for --journal-manager-binary"
	exit 64
fi
if args.has usb-manager-binary && ! usb_manager_binary_path="$(args.require_arg usb-manager-binary)"; then
	log.error "Missing value for --usb-manager-binary"
	exit 64
fi
if args.has log-analysis-binary && ! log_analysis_binary_path="$(args.require_arg log-analysis-binary)"; then
	log.error "Missing value for --log-analysis-binary"
	exit 64
fi
if args.has network-security-binary && ! network_security_binary_path="$(args.require_arg network-security-binary)"; then
	log.error "Missing value for --network-security-binary"
	exit 64
fi
if args.has security-automation-binary && ! security_automation_binary_path="$(args.require_arg security-automation-binary)"; then
	log.error "Missing value for --security-automation-binary"
	exit 64
fi
if args.has operational-safety-automation-binary && ! operational_safety_automation_binary_path="$(args.require_arg operational-safety-automation-binary)"; then
	log.error "Missing value for --operational-safety-automation-binary"
	exit 64
fi
if args.has security-automation-cli-binary && ! security_automation_cli_binary_path="$(args.require_arg security-automation-cli-binary)"; then
	log.error "Missing value for --security-automation-cli-binary"
	exit 64
fi
if args.has litenas-integrity-binary && ! litenas_integrity_binary_path="$(args.require_arg litenas-integrity-binary)"; then
	log.error "Missing value for --litenas-integrity-binary"
	usage >&2
	exit 64
fi
if args.has admin-panel-assets && ! admin_panel_assets_path="$(args.require_arg admin-panel-assets)"; then
	log.error "Missing value for --admin-panel-assets"
	usage >&2
	exit 64
fi
if args.has file-explorer-assets && ! file_explorer_assets_path="$(args.require_arg file-explorer-assets)"; then
	log.error "Missing value for --file-explorer-assets"
	usage >&2
	exit 64
fi
if args.has docker-manager-ui-assets && ! docker_manager_ui_assets_path="$(args.require_arg docker-manager-ui-assets)"; then
	log.error "Missing value for --docker-manager-ui-assets"
	exit 64
fi
if args.has zfs-manager-ui-assets && ! zfs_manager_ui_assets_path="$(args.require_arg zfs-manager-ui-assets)"; then
	log.error "Missing value for --zfs-manager-ui-assets"
	exit 64
fi
if args.has users-manager-ui-assets && ! users_manager_ui_assets_path="$(args.require_arg users-manager-ui-assets)"; then
	log.error "Missing value for --users-manager-ui-assets"
	exit 64
fi
if args.has output-dir && ! output_dir="$(args.require_arg output-dir)"; then
	log.error "Missing value for --output-dir"
	usage >&2
	exit 64
fi

if [ -z "$package_version" ]; then
	package_version="$(packageVersion.localAlpha)"
	should_bump_local_build_counter=1
fi

image_version="$(packageVersion.dockerTag "$package_version")"

package.requireBuildCommands
log.requireCommand realpath "Install coreutils and retry."
package_arch="$(package.resolveArchitecture)"
build.cleanLocalArtifactsOnce

if [ -z "$auth_service_binary_path" ]; then
	auth_service_binary_path="$output_dir/${package_name}-${package_arch}/auth-service"
	"$LITE_NAS_REPO_ROOT/scripts/build-auth-service-binary.sh" \
		"--output=${auth_service_binary_path}"
fi
if [ -z "$rbac_service_binary_path" ]; then
	rbac_service_binary_path="$output_dir/${package_name}-${package_arch}/rbac-service"
	"$LITE_NAS_REPO_ROOT/scripts/build-rbac-service-binary.sh" \
		"--output=${rbac_service_binary_path}"
fi

if [ -z "$system_logging_manager_binary_path" ]; then
	system_logging_manager_binary_path="$output_dir/${package_name}-${package_arch}/system-logging-manager"
	"$LITE_NAS_REPO_ROOT/scripts/build-system-logging-manager-binary.sh" \
		"--output=${system_logging_manager_binary_path}"
fi

if [ -z "$security_logging_manager_binary_path" ]; then
	security_logging_manager_binary_path="$output_dir/${package_name}-${package_arch}/security-logging-manager"
	"$LITE_NAS_REPO_ROOT/scripts/build-security-logging-manager-binary.sh" \
		"--output=${security_logging_manager_binary_path}"
fi

if [ -z "$system_email_notifier_binary_path" ]; then
	system_email_notifier_binary_path="$output_dir/${package_name}-${package_arch}/system-email-notifier"
	"$LITE_NAS_REPO_ROOT/scripts/build-system-email-notifier-binary.sh" \
		"--output=${system_email_notifier_binary_path}"
fi

if [ -z "$security_email_notifier_binary_path" ]; then
	security_email_notifier_binary_path="$output_dir/${package_name}-${package_arch}/security-email-notifier"
	"$LITE_NAS_REPO_ROOT/scripts/build-security-email-notifier-binary.sh" \
		"--output=${security_email_notifier_binary_path}"
fi

if [ -z "$network_metrics_binary_path" ]; then
	network_metrics_binary_path="$output_dir/${package_name}-${package_arch}/network-metrics"
	"$LITE_NAS_REPO_ROOT/scripts/build-network-metrics-binary.sh" \
		"--output=${network_metrics_binary_path}"
fi
if [ -z "$sensor_monitor_binary_path" ]; then
	sensor_monitor_binary_path="$output_dir/${package_name}-${package_arch}/sensor-monitor"
	"$LITE_NAS_REPO_ROOT/scripts/build-sensor-monitor-binary.sh" "--output=$sensor_monitor_binary_path"
fi

if [ -z "$process_metrics_binary_path" ]; then
	process_metrics_binary_path="$output_dir/${package_name}-${package_arch}/process-metrics"
	"$LITE_NAS_REPO_ROOT/scripts/build-process-metrics-binary.sh" \
		"--output=${process_metrics_binary_path}"
fi

if [ -z "$disk_metrics_binary_path" ]; then
	disk_metrics_binary_path="$output_dir/${package_name}-${package_arch}/disk-metrics"
	"$LITE_NAS_REPO_ROOT/scripts/build-disk-metrics-binary.sh" \
		"--output=${disk_metrics_binary_path}"
fi

if [ -z "$service_metrics_binary_path" ]; then
	service_metrics_binary_path="$output_dir/${package_name}-${package_arch}/service-metrics"
	"$LITE_NAS_REPO_ROOT/scripts/build-service-metrics-binary.sh" \
		"--output=${service_metrics_binary_path}"
fi

if [ -z "$system_metrics_binary_path" ]; then
	system_metrics_binary_path="$output_dir/${package_name}-${package_arch}/system-metrics"
	"$LITE_NAS_REPO_ROOT/scripts/build-system-metrics-binary.sh" \
		"--output=${system_metrics_binary_path}"
fi
if [ -z "$zfs_metrics_binary_path" ]; then
	zfs_metrics_binary_path="$output_dir/${package_name}-${package_arch}/zfs-metrics"
	"$LITE_NAS_REPO_ROOT/scripts/build-zfs-metrics-binary.sh" \
		"--output=${zfs_metrics_binary_path}"
fi

if [ -z "$system_logging_manager_cli_binary_path" ]; then
	system_logging_manager_cli_binary_path="$output_dir/${package_name}-${package_arch}/system-logging-manager-cli"
	"$LITE_NAS_REPO_ROOT/scripts/build-system-logging-manager-cli-binary.sh" \
		"--output=${system_logging_manager_cli_binary_path}"
fi

if [ -z "$security_logging_manager_cli_binary_path" ]; then
	security_logging_manager_cli_binary_path="$output_dir/${package_name}-${package_arch}/security-logging-manager-cli"
	"$LITE_NAS_REPO_ROOT/scripts/build-security-logging-manager-cli-binary.sh" \
		"--output=${security_logging_manager_cli_binary_path}"
fi

if [ -z "$system_metrics_cli_binary_path" ]; then
	system_metrics_cli_binary_path="$output_dir/${package_name}-${package_arch}/system-metrics-cli"
	"$LITE_NAS_REPO_ROOT/scripts/build-system-metrics-cli-binary.sh" \
		"--output=${system_metrics_cli_binary_path}"
fi
if [ -z "$network_metrics_cli_binary_path" ]; then
	network_metrics_cli_binary_path="$output_dir/${package_name}-${package_arch}/network-metrics-cli"
	"$LITE_NAS_REPO_ROOT/scripts/build-network-metrics-cli-binary.sh" \
		"--output=${network_metrics_cli_binary_path}"
fi
if [ -z "$zfs_metrics_cli_binary_path" ]; then
	zfs_metrics_cli_binary_path="$output_dir/${package_name}-${package_arch}/zfs-metrics-cli"
	"$LITE_NAS_REPO_ROOT/scripts/build-zfs-metrics-cli-binary.sh" \
		"--output=${zfs_metrics_cli_binary_path}"
fi
if [ -z "$file_writer_binary_path" ]; then
	file_writer_binary_path="$output_dir/${package_name}-${package_arch}/lite-nas-file-writer"
	"$LITE_NAS_REPO_ROOT/scripts/build-file-writer-binary.sh" \
		"--output=${file_writer_binary_path}"
fi
if [ -z "$file_service_binary_path" ]; then
	file_service_binary_path="$output_dir/${package_name}-${package_arch}/file-service"
	"$LITE_NAS_REPO_ROOT/scripts/build-file-service-binary.sh" \
		"--output=${file_service_binary_path}"
fi
if [ -z "$stream_service_binary_path" ]; then
	stream_service_binary_path="$output_dir/${package_name}-${package_arch}/stream-service"
	"$LITE_NAS_REPO_ROOT/scripts/build-stream-service-binary.sh" \
		"--output=${stream_service_binary_path}"
fi

if [ -z "$web_gateway_binary_path" ]; then
	web_gateway_binary_path="$output_dir/${package_name}-${package_arch}/web-gateway"
	"$LITE_NAS_REPO_ROOT/scripts/build-web-gateway-binary.sh" \
		"--output=${web_gateway_binary_path}"
fi
if [ -z "$backup_restore_binary_path" ]; then
	backup_restore_binary_path="$output_dir/${package_name}-${package_arch}/backup-restore"
	"$LITE_NAS_REPO_ROOT/scripts/build-backup-restore-binary.sh" "--output=$backup_restore_binary_path"
fi
if [ -z "$backup_restore_cli_binary_path" ]; then
	backup_restore_cli_binary_path="$output_dir/${package_name}-${package_arch}/backup-restore-cli"
	"$LITE_NAS_REPO_ROOT/scripts/build-backup-restore-cli-binary.sh" "--output=$backup_restore_cli_binary_path"
fi

if [ -z "$moments_assets_path" ]; then
	moments_assets_path="$output_dir/${package_name}-${package_arch}/moments-assets"
	"$LITE_NAS_REPO_ROOT/scripts/build-moments.sh" "--output-dir=${moments_assets_path}"
fi
if [ -z "$moments_model_images_path" ]; then
	model_images_output_dir="$output_dir/${package_name}-${package_arch}/model-images"
	"$LITE_NAS_REPO_ROOT/scripts/build-moments-model-images.sh" \
		"--package-arch=$package_arch" \
		"--version=$package_version" \
		"--output-dir=$model_images_output_dir"
	moments_model_images_path="$model_images_output_dir/moments-model-images-$package_arch.tar.zst"
fi

if [ -z "$resources_monitor_binary_path" ]; then
	resources_monitor_binary_path="$output_dir/${package_name}-${package_arch}/resources-monitor"
	"$LITE_NAS_REPO_ROOT/scripts/build-resources-monitor-binary.sh" \
		"--output=${resources_monitor_binary_path}"
fi
if [ -z "$mount_monitor_binary_path" ]; then
	mount_monitor_binary_path="$output_dir/${package_name}-${package_arch}/mount-monitor"
	"$LITE_NAS_REPO_ROOT/scripts/build-mount-monitor-binary.sh" "--output=$mount_monitor_binary_path"
fi
if [ -z "$antivirus_binary_path" ]; then
	antivirus_binary_path="$output_dir/${package_name}-${package_arch}/antivirus"
	"$LITE_NAS_REPO_ROOT/scripts/build-antivirus-binary.sh" "--output=$antivirus_binary_path"
fi
if [ -z "$system_service_monitor_binary_path" ]; then
	system_service_monitor_binary_path="$output_dir/${package_name}-${package_arch}/system-service-monitor"
	"$LITE_NAS_REPO_ROOT/scripts/build-system-service-monitor-binary.sh" "--output=$system_service_monitor_binary_path"
fi
if [ -z "$service_watchdog_binary_path" ]; then
	service_watchdog_binary_path="$output_dir/${package_name}-${package_arch}/service-watchdog"
	"$LITE_NAS_REPO_ROOT/scripts/build-service-watchdog-binary.sh" "--output=$service_watchdog_binary_path"
fi
if [ -z "$services_manager_binary_path" ]; then
	services_manager_binary_path="$output_dir/${package_name}-${package_arch}/services-manager"
	"$LITE_NAS_REPO_ROOT/scripts/build-services-manager-binary.sh" "--output=$services_manager_binary_path"
fi
if [ -z "$docker_manager_binary_path" ]; then
	docker_manager_binary_path="$output_dir/${package_name}-${package_arch}/docker-manager"
	"$LITE_NAS_REPO_ROOT/scripts/build-docker-manager-binary.sh" "--output=$docker_manager_binary_path"
fi
if [ -z "$zfs_manager_binary_path" ]; then
	zfs_manager_binary_path="$output_dir/${package_name}-${package_arch}/zfs-manager"
	"$LITE_NAS_REPO_ROOT/scripts/build-zfs-manager-binary.sh" "--output=$zfs_manager_binary_path"
fi
if [ -z "$users_manager_binary_path" ]; then
	users_manager_binary_path="$output_dir/${package_name}-${package_arch}/users-manager"
	"$LITE_NAS_REPO_ROOT/scripts/build-users-manager-binary.sh" "--output=$users_manager_binary_path"
fi
if [ -z "$session_manager_binary_path" ]; then
	session_manager_binary_path="$output_dir/${package_name}-${package_arch}/session-manager"
	"$LITE_NAS_REPO_ROOT/scripts/build-session-manager-binary.sh" "--output=$session_manager_binary_path"
fi
if [ -z "$journal_manager_binary_path" ]; then
	journal_manager_binary_path="$output_dir/${package_name}-${package_arch}/journal-manager"
	"$LITE_NAS_REPO_ROOT/scripts/build-journal-manager-binary.sh" "--output=$journal_manager_binary_path"
fi
if [ -z "${usb_manager_binary_path:-}" ]; then
	usb_manager_binary_path="$output_dir/${package_name}-${package_arch}/usb-manager"
	"$LITE_NAS_REPO_ROOT/scripts/build-usb-manager-binary.sh" "--output=$usb_manager_binary_path"
fi
if [ -z "$log_analysis_binary_path" ]; then
	log_analysis_binary_path="$output_dir/${package_name}-${package_arch}/log-analysis"
	"$LITE_NAS_REPO_ROOT/scripts/build-log-analysis-binary.sh" "--output=$log_analysis_binary_path"
fi
if [ -z "${network_security_binary_path:-}" ]; then
	network_security_binary_path="$output_dir/${package_name}-${package_arch}/network-security"
	"$LITE_NAS_REPO_ROOT/scripts/build-network-security-binary.sh" "--output=$network_security_binary_path"
fi
if [ -z "$security_automation_binary_path" ]; then
	security_automation_binary_path="$output_dir/${package_name}-${package_arch}/security-automation"
	"$LITE_NAS_REPO_ROOT/scripts/build-security-automation-binary.sh" "--output=$security_automation_binary_path"
fi
if [ -z "$operational_safety_automation_binary_path" ]; then
	operational_safety_automation_binary_path="$output_dir/${package_name}-${package_arch}/operational-safety-automation"
	"$LITE_NAS_REPO_ROOT/scripts/build-operational-safety-automation-binary.sh" "--output=$operational_safety_automation_binary_path"
fi
if [ -z "$security_automation_cli_binary_path" ]; then
	security_automation_cli_binary_path="$output_dir/${package_name}-${package_arch}/security-automation-cli"
	"$LITE_NAS_REPO_ROOT/scripts/build-security-automation-cli-binary.sh" "--output=$security_automation_cli_binary_path"
fi
if [ -z "$litenas_integrity_binary_path" ]; then
	litenas_integrity_binary_path="$output_dir/${package_name}-${package_arch}/litenas-integrity"
	"$LITE_NAS_REPO_ROOT/scripts/build-litenas-integrity-binary.sh" \
		"--output=${litenas_integrity_binary_path}"
fi

if [ -z "$admin_panel_assets_path" ]; then
	admin_panel_assets_path="$output_dir/${package_name}-${package_arch}/admin-panel-assets"
	"$LITE_NAS_REPO_ROOT/scripts/build-admin-panel.sh" \
		"--output-dir=${admin_panel_assets_path}"
fi

if [ -z "$file_explorer_assets_path" ]; then
	file_explorer_assets_path="$output_dir/${package_name}-${package_arch}/file-explorer-assets"
	"$LITE_NAS_REPO_ROOT/scripts/build-file-explorer.sh" \
		"--output-dir=${file_explorer_assets_path}"
fi
if [ -z "$docker_manager_ui_assets_path" ]; then
	docker_manager_ui_assets_path="$output_dir/${package_name}-${package_arch}/docker-manager-ui"
	"$LITE_NAS_REPO_ROOT/scripts/build-docker-manager-ui.sh" "--output-dir=$docker_manager_ui_assets_path"
fi
if [ -z "$zfs_manager_ui_assets_path" ]; then
	zfs_manager_ui_assets_path="$output_dir/${package_name}-${package_arch}/zfs-manager-ui"
	"$LITE_NAS_REPO_ROOT/scripts/build-zfs-manager-ui.sh" "--output-dir=$zfs_manager_ui_assets_path"
fi

if [ -z "$users_manager_ui_assets_path" ]; then
	users_manager_ui_assets_path="$output_dir/${package_name}-${package_arch}/users-manager-ui"
	"$LITE_NAS_REPO_ROOT/scripts/build-users-manager-ui.sh" "--output-dir=$users_manager_ui_assets_path"
fi

if [ ! -f "$auth_service_binary_path" ]; then
	log.error "Missing auth-service binary: $auth_service_binary_path"
	exit 1
fi
if [ ! -f "$rbac_service_binary_path" ]; then
	log.error "Missing rbac-service binary: $rbac_service_binary_path"
	exit 1
fi

if [ ! -f "$system_logging_manager_binary_path" ]; then
	log.error "Missing system-logging-manager binary: $system_logging_manager_binary_path"
	exit 1
fi

if [ ! -f "$security_logging_manager_binary_path" ]; then
	log.error "Missing security-logging-manager binary: $security_logging_manager_binary_path"
	exit 1
fi

if [ ! -f "$system_email_notifier_binary_path" ]; then
	log.error "Missing system-email-notifier binary: $system_email_notifier_binary_path"
	exit 1
fi

if [ ! -f "$security_email_notifier_binary_path" ]; then
	log.error "Missing security-email-notifier binary: $security_email_notifier_binary_path"
	exit 1
fi

if [ ! -f "$network_metrics_binary_path" ]; then
	log.error "Missing network-metrics binary: $network_metrics_binary_path"
	exit 1
fi
if [ ! -f "$sensor_monitor_binary_path" ]; then
	log.error "Missing sensor-monitor binary: $sensor_monitor_binary_path"
	exit 1
fi

if [ ! -f "$process_metrics_binary_path" ]; then
	log.error "Missing process-metrics binary: $process_metrics_binary_path"
	exit 1
fi

if [ ! -f "$disk_metrics_binary_path" ]; then
	log.error "Missing disk-metrics binary: $disk_metrics_binary_path"
	exit 1
fi

if [ ! -f "$service_metrics_binary_path" ]; then
	log.error "Missing service-metrics binary: $service_metrics_binary_path"
	exit 1
fi

if [ ! -f "$system_metrics_binary_path" ]; then
	log.error "Missing system-metrics binary: $system_metrics_binary_path"
	exit 1
fi
if [ ! -f "$zfs_metrics_binary_path" ]; then
	log.error "Missing zfs-metrics binary: $zfs_metrics_binary_path"
	exit 1
fi

if [ ! -f "$system_logging_manager_cli_binary_path" ]; then
	log.error "Missing system-logging-manager-cli binary: $system_logging_manager_cli_binary_path"
	exit 1
fi

if [ ! -f "$security_logging_manager_cli_binary_path" ]; then
	log.error "Missing security-logging-manager-cli binary: $security_logging_manager_cli_binary_path"
	exit 1
fi

if [ ! -f "$system_metrics_cli_binary_path" ]; then
	log.error "Missing system-metrics-cli binary: $system_metrics_cli_binary_path"
	exit 1
fi
if [ ! -f "$network_metrics_cli_binary_path" ]; then
	log.error "Missing network-metrics-cli binary: $network_metrics_cli_binary_path"
	exit 1
fi
if [ ! -f "$zfs_metrics_cli_binary_path" ]; then
	log.error "Missing zfs-metrics-cli binary: $zfs_metrics_cli_binary_path"
	exit 1
fi
if [ ! -f "$file_writer_binary_path" ]; then
	log.error "Missing file-writer binary: $file_writer_binary_path"
	exit 1
fi
if [ ! -f "$file_service_binary_path" ]; then
	log.error "Missing file-service binary: $file_service_binary_path"
	exit 1
fi
if [ ! -f "$stream_service_binary_path" ]; then
	log.error "Missing stream-service binary: $stream_service_binary_path"
	exit 1
fi

if [ ! -f "$web_gateway_binary_path" ]; then
	log.error "Missing web-gateway binary: $web_gateway_binary_path"
	exit 1
fi
if [ ! -f "$backup_restore_binary_path" ] || [ ! -f "$backup_restore_cli_binary_path" ]; then
	log.error "Missing backup-restore service or CLI binary"
	exit 1
fi
if [ ! -f "$moments_assets_path/index.html" ] || [ ! -d "$moments_assets_path/assets" ] || [ ! -f "$moments_model_images_path" ]; then
	log.error "Missing Moments frontend assets or service image archive."
	exit 1
fi
moments_assets_path="$(realpath -- "$moments_assets_path")"
moments_model_images_path="$(realpath -- "$moments_model_images_path")"

if [ ! -f "$resources_monitor_binary_path" ]; then
	log.error "Missing resources-monitor binary: $resources_monitor_binary_path"
	exit 1
fi
if [ ! -f "$mount_monitor_binary_path" ]; then
	log.error "Missing mount-monitor binary: $mount_monitor_binary_path"
	exit 1
fi
if [ ! -f "$antivirus_binary_path" ]; then
	log.error "Missing antivirus binary: $antivirus_binary_path"
	exit 1
fi
if [ ! -f "$system_service_monitor_binary_path" ]; then
	log.error "Missing system-service-monitor binary: $system_service_monitor_binary_path"
	exit 1
fi
if [ ! -f "$service_watchdog_binary_path" ]; then
	log.error "Missing service-watchdog binary: $service_watchdog_binary_path"
	exit 1
fi
if [ ! -f "$services_manager_binary_path" ] || [ ! -f "$session_manager_binary_path" ] || [ ! -f "$journal_manager_binary_path" ]; then
	log.error "Missing host-manager binary"
	exit 1
fi
if [ ! -f "$docker_manager_binary_path" ]; then
	log.error "Missing Docker Manager binary: $docker_manager_binary_path"
	exit 1
fi
if [ ! -f "$zfs_manager_binary_path" ]; then
	log.error "Missing zfs-manager binary: $zfs_manager_binary_path"
	exit 1
fi
if [ ! -f "$users_manager_binary_path" ]; then
	log.error "Missing users-manager binary: $users_manager_binary_path"
	exit 1
fi
if [ ! -f "$usb_manager_binary_path" ]; then
	log.error "Missing usb-manager binary: $usb_manager_binary_path"
	exit 1
fi
docker_manager_image_archive_path="$output_dir/${package_name}-${package_arch}/docker-manager-image.tar"
mkdir -p -- "$(dirname -- "$docker_manager_image_archive_path")"
docker_manager_image_build_dir="$(mktemp -d)"
install -m 0755 -- "$docker_manager_binary_path" "$docker_manager_image_build_dir/docker-manager"
install -m 0644 -- "$LITE_NAS_REPO_ROOT/docker/docker-manager/passwd" "$docker_manager_image_build_dir/passwd"
install -m 0644 -- "$LITE_NAS_REPO_ROOT/docker/docker-manager/group" "$docker_manager_image_build_dir/group"
docker build --platform "linux/$package_arch" --tag "lite-nas/docker-manager:$image_version" \
	--file "$LITE_NAS_REPO_ROOT/docker/docker-manager/Dockerfile" "$docker_manager_image_build_dir"
docker save --output "$docker_manager_image_archive_path" "lite-nas/docker-manager:$image_version"
rm -rf "$docker_manager_image_build_dir"
zfs_manager_image_archive_path="$output_dir/${package_name}-${package_arch}/zfs-manager-image.tar"
mkdir -p -- "$(dirname -- "$zfs_manager_image_archive_path")"
zfs_manager_image_build_dir="$(mktemp -d)"
install -m 0755 -- "$zfs_manager_binary_path" "$zfs_manager_image_build_dir/zfs-manager"
# The Moments archive exports service images, so build the shared base tag here
# before assembling the Auth, ZFS, and Users Manager images for the package.
docker build --platform "linux/$package_arch" --tag lite-nas/lite-nas-base:1.0.0 \
	--file "$LITE_NAS_REPO_ROOT/docker/lite-nas-base/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/lite-nas-base"
postgresql_image_archive_path="$output_dir/${package_name}-${package_arch}/postgresql-image.tar"
docker build --no-cache --platform "linux/$package_arch" --tag "lite-nas/postgresql:$image_version" \
	"$LITE_NAS_REPO_ROOT/docker/postgresql"
docker save --output "$postgresql_image_archive_path" "lite-nas/postgresql:$image_version"
# ZFS Manager and Metrics share this internal ZFS runtime stage.
docker build --platform "linux/$package_arch" --tag lite-nas/lite-nas-zfs:1.0.0 \
	--file "$LITE_NAS_REPO_ROOT/docker/lite-nas-zfs/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/lite-nas-zfs"
antivirus_image_archive_path="$output_dir/${package_name}-${package_arch}/antivirus-image.tar"
antivirus_image_build_dir="$(mktemp -d)"
if ! cp -a -- "$LITE_NAS_REPO_ROOT/docker/antivirus/." "$antivirus_image_build_dir/" ||
	! install -m 0755 -- "$antivirus_binary_path" "$antivirus_image_build_dir/antivirus" ||
	! docker build --platform "linux/$package_arch" --tag "lite-nas/antivirus:$image_version" \
		--file "$LITE_NAS_REPO_ROOT/docker/antivirus/Dockerfile" "$antivirus_image_build_dir" ||
	! docker save --output "$antivirus_image_archive_path" "lite-nas/antivirus:$image_version"; then
	rm -rf -- "$antivirus_image_build_dir"
	exit 1
fi
rm -rf -- "$antivirus_image_build_dir"
nginx_image_archive_path="$output_dir/${package_name}-${package_arch}/nginx-image.tar"
docker build --platform "linux/$package_arch" --tag "lite-nas/nginx:$image_version" \
	--file "$LITE_NAS_REPO_ROOT/docker/nginx/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/nginx"
docker save --output "$nginx_image_archive_path" "lite-nas/nginx:$image_version"
sharing_build_dir="$output_dir/${package_name}-${package_arch}/share-managers"
GOARCH="$package_arch" "$LITE_NAS_REPO_ROOT/scripts/build-share-managers.sh" --output-dir="$sharing_build_dir"
for protocol in samba nfs; do
	sharing_context="$sharing_build_dir/$protocol"
	mkdir -p "$sharing_context"
	cp -a -- "$LITE_NAS_REPO_ROOT/docker/$protocol/." "$sharing_context/"
	install -m 0755 -- "$sharing_build_dir/$protocol-manager" "$sharing_build_dir/share-container" "$sharing_context/"
	docker build --platform "linux/$package_arch" --tag "lite-nas/$protocol:$image_version" "$sharing_context"
	docker save --output "$output_dir/${package_name}-${package_arch}/$protocol-image.tar" "lite-nas/$protocol:$image_version"
done
nats_image_archive_path="$output_dir/${package_name}-${package_arch}/nats-image.tar"
docker build --platform "linux/$package_arch" --tag "lite-nas/nats:$image_version" \
	--file "$LITE_NAS_REPO_ROOT/docker/nats/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/nats"
docker save --output "$nats_image_archive_path" "lite-nas/nats:$image_version"
postfix_image_archive_path="$output_dir/${package_name}-${package_arch}/postfix-image.tar"
docker build --platform "linux/$package_arch" --tag "lite-nas/postfix:$image_version" \
	--file "$LITE_NAS_REPO_ROOT/docker/postfix/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/postfix"
docker save --output "$postfix_image_archive_path" "lite-nas/postfix:$image_version"
auth_service_image_archive_path="$output_dir/${package_name}-${package_arch}/auth-service-image.tar"
auth_service_image_build_dir="$(mktemp -d)"
install -m 0755 -- "$auth_service_binary_path" "$auth_service_image_build_dir/auth-service"
docker build --platform "linux/$package_arch" --tag "lite-nas/auth-service:$image_version" \
	--file "$LITE_NAS_REPO_ROOT/docker/auth-service/Dockerfile" "$auth_service_image_build_dir"
docker save --output "$auth_service_image_archive_path" "lite-nas/auth-service:$image_version"
rm -rf "$auth_service_image_build_dir"
docker build --platform "linux/$package_arch" --tag "lite-nas/zfs-manager:$image_version" \
	--file "$LITE_NAS_REPO_ROOT/docker/zfs-manager/Dockerfile" "$zfs_manager_image_build_dir"
docker save --output "$zfs_manager_image_archive_path" "lite-nas/zfs-manager:$image_version"
rm -rf "$zfs_manager_image_build_dir"
zfs_metrics_image_archive_path="$output_dir/${package_name}-${package_arch}/zfs-metrics-image.tar"
zfs_metrics_image_build_dir="$(mktemp -d)"
install -m 0755 -- "$zfs_metrics_binary_path" "$zfs_metrics_image_build_dir/zfs-metrics"
docker build --platform "linux/$package_arch" --tag "lite-nas/zfs-metrics:$image_version" \
	--file "$LITE_NAS_REPO_ROOT/docker/zfs-metrics/Dockerfile" "$zfs_metrics_image_build_dir"
docker save --output "$zfs_metrics_image_archive_path" "lite-nas/zfs-metrics:$image_version"
rm -rf "$zfs_metrics_image_build_dir"
users_manager_image_archive_path="$output_dir/${package_name}-${package_arch}/users-manager-image.tar"
users_manager_image_build_dir="$(mktemp -d)"
install -m 0755 -- "$users_manager_binary_path" "$users_manager_image_build_dir/users-manager"
docker build --platform "linux/$package_arch" --tag "lite-nas/users-manager:$image_version" \
	--file "$LITE_NAS_REPO_ROOT/docker/users-manager/Dockerfile" "$users_manager_image_build_dir"
docker save --output "$users_manager_image_archive_path" "lite-nas/users-manager:$image_version"
rm -rf "$users_manager_image_build_dir"

for tunnel in cloudflared tailscale; do
	docker build --platform "linux/$package_arch" --tag "lite-nas/$tunnel:$image_version" \
		--file "$LITE_NAS_REPO_ROOT/docker/$tunnel/Dockerfile" "$LITE_NAS_REPO_ROOT/configs/optional-containers"
	docker save --output "$output_dir/${package_name}-${package_arch}/$tunnel-image.tar" "lite-nas/$tunnel:$image_version"
done

network_management_build_dir="$output_dir/${package_name}-${package_arch}/network-management"
GOARCH="$package_arch" "$LITE_NAS_REPO_ROOT/scripts/build-network-management.sh" "$network_management_build_dir"
for containerized_service in litenas-integrity usb-manager journal-manager network-manager firewall-manager; do
	containerized_binary_name="$containerized_service"
	case "$containerized_service" in
	network-manager | firewall-manager)
		containerized_binary_name=network-managers
		containerized_binary_path="$network_management_build_dir/$containerized_binary_name"
		;;
	*)
		binary_path_variable="${containerized_service//-/_}_binary_path"
		containerized_binary_path="${!binary_path_variable}"
		;;
	esac
	containerized_image_archive_path="$output_dir/${package_name}-${package_arch}/${containerized_service}-image.tar"
	containerized_image_build_dir="$(mktemp -d)"
	if ! cp -a -- "$LITE_NAS_REPO_ROOT/docker/$containerized_service/." "$containerized_image_build_dir/" ||
		! install -m 0755 -- "$containerized_binary_path" "$containerized_image_build_dir/$containerized_binary_name" ||
		! docker build --platform "linux/$package_arch" --tag "lite-nas/$containerized_service:$image_version" \
			--file "$LITE_NAS_REPO_ROOT/docker/$containerized_service/Dockerfile" "$containerized_image_build_dir" ||
		! docker save --output "$containerized_image_archive_path" "lite-nas/$containerized_service:$image_version"; then
		rm -rf -- "$containerized_image_build_dir"
		exit 1
	fi
	rm -rf -- "$containerized_image_build_dir"
done

for containerized_service in \
	backup-restore \
	rbac-service \
	system-email-notifier \
	security-email-notifier \
	system-logging-manager \
	security-logging-manager \
	system-metrics \
	web-gateway \
	resources-monitor \
	network-metrics \
	process-metrics \
	disk-metrics \
	sensor-monitor \
	stream-service \
	log-analysis \
	network-security \
	security-automation \
	operational-safety-automation \
	mount-monitor \
	service-metrics \
	session-manager \
	system-service-monitor \
	service-watchdog \
	services-manager; do
	binary_path_variable="${containerized_service//-/_}_binary_path"
	containerized_binary_path="${!binary_path_variable}"
	containerized_image_archive_path="$output_dir/${package_name}-${package_arch}/${containerized_service}-image.tar"
	containerized_image_build_dir="$(mktemp -d)"
	if ! install -m 0755 -- "$containerized_binary_path" "$containerized_image_build_dir/$containerized_service" ||
		! docker build --platform "linux/$package_arch" --tag "lite-nas/$containerized_service:$image_version" \
			--file "$LITE_NAS_REPO_ROOT/docker/$containerized_service/Dockerfile" "$containerized_image_build_dir" ||
		! docker save --output "$containerized_image_archive_path" "lite-nas/$containerized_service:$image_version"; then
		rm -rf -- "$containerized_image_build_dir"
		exit 1
	fi
	rm -rf -- "$containerized_image_build_dir"
done

stream_service_image_archive_path="$output_dir/${package_name}-${package_arch}/stream-service-image.tar"
file_service_image_archive_path="$output_dir/${package_name}-${package_arch}/file-service-image.tar"
file_service_image_build_dir="$(mktemp -d)"
if ! cp -a -- "$LITE_NAS_REPO_ROOT/docker/file-service/." "$file_service_image_build_dir/" ||
	! install -m 0755 -- "$file_service_binary_path" "$file_service_image_build_dir/file-service" ||
	! install -m 0755 -- "$file_writer_binary_path" "$file_service_image_build_dir/lite-nas-file-writer" ||
	! docker build --platform "linux/$package_arch" --tag "lite-nas/file-service:$image_version" \
		--file "$LITE_NAS_REPO_ROOT/docker/file-service/Dockerfile" "$file_service_image_build_dir" ||
	! docker save --output "$file_service_image_archive_path" "lite-nas/file-service:$image_version"; then
	rm -rf -- "$file_service_image_build_dir"
	exit 1
fi
rm -rf -- "$file_service_image_build_dir"

if [ ! -f "$log_analysis_binary_path" ]; then
	log.error "Missing log-analysis binary: $log_analysis_binary_path"
	exit 1
fi
if [ ! -f "$network_security_binary_path" ]; then
	log.error "Missing network-security binary: $network_security_binary_path"
	exit 1
fi
if [ ! -f "$security_automation_binary_path" ] || [ ! -f "$security_automation_cli_binary_path" ]; then
	log.error "Missing security-automation service or CLI binary"
	exit 1
fi
if [ ! -f "$operational_safety_automation_binary_path" ]; then
	log.error "Missing operational-safety-automation binary: $operational_safety_automation_binary_path"
	exit 1
fi
if [ ! -f "$litenas_integrity_binary_path" ]; then
	log.error "Missing litenas-integrity binary: $litenas_integrity_binary_path"
	exit 1
fi

adminPanelAssets.validateBuildOutput "$admin_panel_assets_path"
if [ ! -f "$file_explorer_assets_path/index.html" ] || [ ! -d "$file_explorer_assets_path/assets" ]; then
	log.error "Missing File Explorer Vite assets in: $file_explorer_assets_path"
	exit 1
fi
file_explorer_assets_path="$(realpath -- "$file_explorer_assets_path")"
if [ ! -f "$docker_manager_ui_assets_path/index.html" ] || [ ! -d "$docker_manager_ui_assets_path/assets" ]; then
	log.error "Missing Docker Manager Vite assets in: $docker_manager_ui_assets_path"
	exit 1
fi
docker_manager_ui_assets_path="$(realpath -- "$docker_manager_ui_assets_path")"
if [ ! -f "$zfs_manager_ui_assets_path/index.html" ] || [ ! -d "$zfs_manager_ui_assets_path/assets" ]; then
	log.error "Missing ZFS Manager Vite assets in: $zfs_manager_ui_assets_path"
	exit 1
fi
zfs_manager_ui_assets_path="$(realpath -- "$zfs_manager_ui_assets_path")"

package_root="$output_dir/${package_name}_${package_version}_${package_arch}.root"
deb_path="$output_dir/${package_name}_${package_version}_${package_arch}.deb"

log.pushTask "Preparing Debian package root for ${package_name} ${package_version} (${package_arch})"
package.prepareMetadata \
	"$package_arch" \
	"$package_version" \
	"$package_template_dir" \
	"$package_root"
cp "$package_template_dir/DEBIAN/templates" "$package_root/DEBIAN/templates"
for maintainer_script in config postinst prerm postrm; do
	package.installMaintainerScript "$package_template_dir" "$package_root" "$maintainer_script"
done

package.copyTree "$package_template_dir/usr/share" "$package_root/usr/share"
gzip -n -9 "$package_root/usr/share/doc/$package_name/changelog.Debian"

package.copyTree "$LITE_NAS_REPO_ROOT/configs" "$package_root/usr/libexec/lite-nas/configs"
package.copyTree "$LITE_NAS_REPO_ROOT/scripts/config" "$package_root/usr/libexec/lite-nas/scripts/config"
package.copyTree "$LITE_NAS_REPO_ROOT/scripts/helpers" "$package_root/usr/libexec/lite-nas/scripts/helpers"
package.copyTree "$LITE_NAS_REPO_ROOT/scripts/deploy" "$package_root/usr/libexec/lite-nas/scripts/deploy"
package.copyTree "$LITE_NAS_REPO_ROOT/scripts/runtime" "$package_root/usr/libexec/lite-nas/scripts/runtime"
# Local validation can create Python bytecode beside deploy helpers; it is not package source.
find "$package_root/usr/libexec/lite-nas" -type d -name __pycache__ -prune -exec rm -r -- {} +
find "$package_root/usr/libexec/lite-nas" -type f -name '*.pyc' -delete
install -D -m 0755 "$LITE_NAS_REPO_ROOT/scripts/deploy-configs.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/deploy-configs.sh"
install -D -m 0755 "$LITE_NAS_REPO_ROOT/scripts/install-runtime-dependencies.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/install-runtime-dependencies.sh"
install -D -m 0755 "$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/rotate-nats-certificates.sh"
install -D -m 0755 "$LITE_NAS_REPO_ROOT/scripts/rotate-nginx-certificates.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/rotate-nginx-certificates.sh"
install -D -m 0755 "$LITE_NAS_REPO_ROOT/scripts/rotate-auth-token-certificates.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/rotate-auth-token-certificates.sh"
install -D -m 0755 "$LITE_NAS_REPO_ROOT/scripts/rotate-user-password.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/rotate-user-password.sh"
install -D -m 0755 "$LITE_NAS_REPO_ROOT/scripts/runtime/sensor-monitor-container.sh" \
	"$package_root/usr/libexec/lite-nas/sensor-monitor-container"
install -D -m 0644 -- "$auth_service_image_archive_path" "$package_root/usr/libexec/lite-nas/auth-service-image.tar"
install -D -m 0755 "$system_logging_manager_cli_binary_path" \
	"$package_root/usr/libexec/lite-nas/system-logging-manager-cli"
install -D -m 0755 "$security_logging_manager_cli_binary_path" \
	"$package_root/usr/libexec/lite-nas/security-logging-manager-cli"
install -D -m 0755 "$system_metrics_cli_binary_path" \
	"$package_root/usr/libexec/lite-nas/system-metrics-cli"
install -D -m 0755 "$network_metrics_cli_binary_path" \
	"$package_root/usr/libexec/lite-nas/network-metrics-cli"
install -D -m 0755 "$zfs_metrics_cli_binary_path" \
	"$package_root/usr/libexec/lite-nas/zfs-metrics-cli"
install -D -m 0644 "$file_service_image_archive_path" \
	"$package_root/usr/libexec/lite-nas/file-service-image.tar"
install -D -m 0644 "$stream_service_image_archive_path" \
	"$package_root/usr/libexec/lite-nas/stream-service-image.tar"
install -d -m 0755 "$package_root/usr/bin"
ln -sfn /usr/libexec/lite-nas/system-logging-manager-cli \
	"$package_root/usr/bin/system-logging-manager-cli"
ln -sfn /usr/libexec/lite-nas/security-logging-manager-cli \
	"$package_root/usr/bin/security-logging-manager-cli"
ln -sfn /usr/libexec/lite-nas/security-automation-cli \
	"$package_root/usr/bin/security-automation-cli"
ln -sfn /usr/libexec/lite-nas/system-metrics-cli \
	"$package_root/usr/bin/system-metrics-cli"
ln -sfn /usr/libexec/lite-nas/network-metrics-cli \
	"$package_root/usr/bin/network-metrics-cli"
ln -sfn /usr/libexec/lite-nas/zfs-metrics-cli \
	"$package_root/usr/bin/zfs-metrics-cli"
ln -sfn /usr/libexec/lite-nas/scripts/rotate-user-password.sh \
	"$package_root/usr/bin/lite-nas-rotate-password"
install -D -m 0755 "$backup_restore_cli_binary_path" \
	"$package_root/usr/libexec/lite-nas/backup-restore-cli"
ln -sfn /usr/libexec/lite-nas/backup-restore-cli \
	"$package_root/usr/bin/backup-restore-cli"
install -D -m 0644 "$LITE_NAS_REPO_ROOT/services/moments/data/cities1000.zip" \
	"$package_root/usr/share/lite-nas/moments/cities1000.zip"
install -D -m 0644 "$LITE_NAS_REPO_ROOT/services/moments/data/README.md" \
	"$package_root/usr/share/lite-nas/moments/GEONAMES-ATTRIBUTION.md"
package.copyTree "$moments_assets_path" \
	"$package_root/usr/libexec/lite-nas/moments-assets"
install -D -m 0644 "$moments_model_images_path" \
	"$package_root/usr/libexec/lite-nas/moments-model-images.tar.zst"
printf '%s\n' "$(moments.imageTag "$package_version" api)" >"$package_root/usr/libexec/lite-nas/moments-image-tag"
printf '%s\n' "$(moments.imageTag "$package_version" media-processor)" >"$package_root/usr/libexec/lite-nas/moments-media-processor-image-tag"
printf '%s\n' "$(moments.imageTag "$package_version" captions)" >"$package_root/usr/libexec/lite-nas/moments-captions-image-tag"
printf '%s\n' "$(moments.imageTag "$package_version" vectors)" >"$package_root/usr/libexec/lite-nas/moments-vectors-image-tag"
printf '%s\n' "$(moments.imageTag "$package_version" translate)" >"$package_root/usr/libexec/lite-nas/moments-translate-image-tag"
chmod 0644 "$package_root/usr/libexec/lite-nas/moments-image-tag" "$package_root/usr/libexec/lite-nas/moments-media-processor-image-tag" "$package_root/usr/libexec/lite-nas/moments-captions-image-tag" "$package_root/usr/libexec/lite-nas/moments-vectors-image-tag" "$package_root/usr/libexec/lite-nas/moments-translate-image-tag"
install -D -m 0644 -- "$docker_manager_image_archive_path" "$package_root/usr/libexec/lite-nas/docker-manager-image.tar"
install -D -m 0644 -- "$nginx_image_archive_path" "$package_root/usr/libexec/lite-nas/nginx-image.tar"
install -D -m 0644 -- "$nats_image_archive_path" "$package_root/usr/libexec/lite-nas/nats-image.tar"
(
	cd "$LITE_NAS_REPO_ROOT/shared/go"
	CGO_ENABLED=0 GOOS=linux GOARCH="$package_arch" go build -o "$package_root/usr/libexec/lite-nas/nats-cli-relay" ./cmd/nats-cli-relay
	CGO_ENABLED=0 GOOS=linux GOARCH="$package_arch" go build -o "$package_root/usr/libexec/lite-nas/" ./cmd/web-ingress ./cmd/moments-geocoder
)
install -D -m 0644 -- "$postgresql_image_archive_path" "$package_root/usr/libexec/lite-nas/postgresql-image.tar"
for protocol in samba nfs; do
	install -D -m 0644 -- "$output_dir/${package_name}-${package_arch}/$protocol-image.tar" \
		"$package_root/usr/libexec/lite-nas/$protocol-image.tar"
done
install -D -m 0755 -- "$sharing_build_dir/share-sources" "$package_root/usr/libexec/lite-nas/share-sources"
install -D -m 0755 -- "$LITE_NAS_REPO_ROOT/scripts/deploy-share-managers.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/deploy-share-managers.sh"
install -D -m 0644 -- "$postfix_image_archive_path" "$package_root/usr/libexec/lite-nas/postfix-image.tar"
install -D -m 0755 -- "$usb_manager_binary_path" "$package_root/usr/libexec/lite-nas/usb-manager-host"
install -D -m 0644 -- "$antivirus_image_archive_path" "$package_root/usr/libexec/lite-nas/antivirus-image.tar"
for containerized_service in litenas-integrity usb-manager journal-manager cloudflared tailscale; do
	install -D -m 0644 -- \
		"$output_dir/${package_name}-${package_arch}/${containerized_service}-image.tar" \
		"$package_root/usr/libexec/lite-nas/${containerized_service}-image.tar"
done
for containerized_service in \
	backup-restore \
	rbac-service \
	system-email-notifier \
	security-email-notifier \
	system-logging-manager \
	security-logging-manager \
	system-metrics \
	web-gateway \
	resources-monitor \
	network-metrics \
	network-manager \
	firewall-manager \
	process-metrics \
	disk-metrics \
	sensor-monitor \
	log-analysis \
	network-security \
	security-automation \
	operational-safety-automation \
	mount-monitor \
	service-metrics \
	session-manager \
	system-service-monitor \
	service-watchdog \
	services-manager; do
	install -D -m 0644 -- \
		"$output_dir/${package_name}-${package_arch}/${containerized_service}-image.tar" \
		"$package_root/usr/libexec/lite-nas/${containerized_service}-image.tar"
done
install -D -m 0755 -- "$zfs_manager_binary_path" "$package_root/usr/libexec/lite-nas/zfs-manager"
install -D -m 0644 -- "$zfs_manager_image_archive_path" "$package_root/usr/libexec/lite-nas/zfs-manager-image.tar"
install -D -m 0644 -- "$zfs_metrics_image_archive_path" "$package_root/usr/libexec/lite-nas/zfs-metrics-image.tar"
install -D -m 0755 -- "$users_manager_binary_path" "$package_root/usr/libexec/lite-nas/users-manager"
install -D -m 0644 -- "$users_manager_image_archive_path" "$package_root/usr/libexec/lite-nas/users-manager-image.tar"
install -D -m 0755 "$network_management_build_dir/network-managers" "$package_root/usr/libexec/lite-nas/network-managers"
package.copyTree "$network_management_build_dir/ui" "$package_root/usr/share/lite-nas/network-management"
install -D -m 0644 "$LITE_NAS_REPO_ROOT/apps/network-management/nginx/network-management.conf" \
	"$package_root/usr/share/lite-nas/network-management/nginx/network-management.conf"
install -D -m 0755 "$security_automation_binary_path" "$package_root/usr/libexec/lite-nas/security-automation"
install -D -m 0755 "$operational_safety_automation_binary_path" "$package_root/usr/libexec/lite-nas/operational-safety-automation"
install -D -m 0755 "$security_automation_cli_binary_path" "$package_root/usr/libexec/lite-nas/security-automation-cli"
package.copyTree "$admin_panel_assets_path" \
	"$package_root/usr/libexec/lite-nas/admin-panel-assets"
adminPanelAssets.installFlat \
	"$admin_panel_assets_path" \
	"$package_root/usr/share/lite-nas/web-gateway/assets"
package.copyTree "$file_explorer_assets_path" \
	"$package_root/usr/share/lite-nas/file-explorer"
package.copyTree "$docker_manager_ui_assets_path" \
	"$package_root/usr/share/lite-nas/docker-manager"
install -D -m 0644 "$LITE_NAS_REPO_ROOT/apps/docker-manager/nginx/docker-manager.conf" \
	"$package_root/usr/share/lite-nas/docker-manager/nginx/docker-manager.conf"
package.copyTree "$users_manager_ui_assets_path" \
	"$package_root/usr/share/lite-nas/users-manager"
install -D -m 0644 "$LITE_NAS_REPO_ROOT/apps/users-manager/nginx/users-manager.conf" \
	"$package_root/usr/share/lite-nas/users-manager/nginx/users-manager.conf"
package.copyTree "$zfs_manager_ui_assets_path" \
	"$package_root/usr/share/lite-nas/zfs-manager"
install -D -m 0644 "$LITE_NAS_REPO_ROOT/apps/zfs-manager/nginx/zfs-manager.conf" \
	"$package_root/usr/share/lite-nas/zfs-manager/nginx/zfs-manager.conf"
install -D -m 0644 \
	"$LITE_NAS_REPO_ROOT/packaging/debian/lite-nas-file-explorer/nginx/file-explorer.conf" \
	"$package_root/usr/share/lite-nas/file-explorer/nginx/file-explorer.conf"

embedded_ui_root="$package_root/usr/share/lite-nas"
install -d -m 0755 "$embedded_ui_root/nginx"
for app in backup-restore usbguard security-tasks automation; do
	ui_assets_path="$output_dir/${package_name}-${package_arch}/$app-ui"
	"$LITE_NAS_REPO_ROOT/scripts/build-$app-ui.sh" "--output-dir=$ui_assets_path"
	if [ ! -f "$ui_assets_path/index.html" ] || [ ! -d "$ui_assets_path/assets" ]; then
		log.error "Missing $app Vite assets in: $ui_assets_path"
		exit 1
	fi

	package.copyTree "$ui_assets_path" "$embedded_ui_root/$app"
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/apps/$app/nginx/$app.conf" \
		"$embedded_ui_root/$app/nginx/$app.conf"
	ln -sfn "../$app/nginx/$app.conf" "$embedded_ui_root/nginx/$app.conf"
done

find "$package_root/usr/libexec/lite-nas/scripts" -type f -name "*.sh" -exec chmod 0755 {} +

find "$package_root/usr" -type d -exec chmod 0755 {} +
find "$package_root/usr" -type f -exec chmod 0644 {} +
# Keep executable mode on real binaries and scripts only; the usr/bin entries are symlinks.
chmod 0755 \
	"$package_root/usr/libexec/lite-nas/usb-manager-host" \
	"$package_root/usr/libexec/lite-nas/share-sources" \
	"$package_root/usr/libexec/lite-nas/nats-cli-relay" \
	"$package_root/usr/libexec/lite-nas/web-ingress" \
	"$package_root/usr/libexec/lite-nas/moments-geocoder" \
	"$package_root/usr/libexec/lite-nas/zfs-manager" \
	"$package_root/usr/libexec/lite-nas/users-manager" \
	"$package_root/usr/libexec/lite-nas/network-managers" \
	"$package_root/usr/libexec/lite-nas/security-automation" \
	"$package_root/usr/libexec/lite-nas/operational-safety-automation" \
	"$package_root/usr/libexec/lite-nas/security-automation-cli" \
	"$package_root/usr/libexec/lite-nas/system-logging-manager-cli" \
	"$package_root/usr/libexec/lite-nas/security-logging-manager-cli" \
	"$package_root/usr/libexec/lite-nas/system-metrics-cli" \
	"$package_root/usr/libexec/lite-nas/network-metrics-cli" \
	"$package_root/usr/libexec/lite-nas/zfs-metrics-cli" \
	"$package_root/usr/libexec/lite-nas/backup-restore-cli" \
	"$package_root/usr/libexec/lite-nas/sensor-monitor-container" \
	"$package_root/usr/libexec/lite-nas/scripts/deploy-configs.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/runtime/deploy-package-runtime.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/install-runtime-dependencies.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/rotate-auth-token-certificates.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/rotate-nats-certificates.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/rotate-nginx-certificates.sh" \
	"$package_root/usr/libexec/lite-nas/scripts/rotate-user-password.sh"
find "$package_root/usr/libexec/lite-nas/scripts" "$package_root/usr/libexec/lite-nas/configs/optional-containers" \
	-type f -name "*.sh" -exec chmod 0755 {} +

# Packaged launchers and standalone optional updaters share the archive version.
printf '%s\n' "$image_version" >"$package_root/usr/libexec/lite-nas/scripts/config/docker-image-version"
printf '%s\n' "$image_version" >"$package_root/usr/libexec/lite-nas/configs/optional-containers/image-version"
find "$package_root/usr/libexec/lite-nas/configs/etc/systemd/system" -type f -name '*.service' \
	-exec sed -i "s/@LITE_NAS_IMAGE_TAG@/$image_version/g" {} +

package.writeMd5sums "$package_root"
chmod 0755 "$package_root/DEBIAN"
log.popTask

log.pushTask "Building Debian package ${deb_path}"
dpkg-deb --root-owner-group --build "$package_root" "$deb_path"
log.popTask

if [ "$should_bump_local_build_counter" -eq 1 ]; then
	packageVersion.bumpLocalBuildCounter
fi

log.info "Built Debian package: $deb_path"
