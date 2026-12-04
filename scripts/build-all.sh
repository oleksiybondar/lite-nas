#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"

cd "$LITE_NAS_REPO_ROOT"

output_dir=""

usage() {
	cat <<'MSG'
Usage: scripts/build-all.sh [options]

Options:
  --output-dir PATH   Output directory. Defaults to .build/all/linux-<arch>
  -h, --help          Show this help.
MSG
}

for arg in "$@"; do
	case "$arg" in
	--output-dir=*)
		output_dir="${arg#--output-dir=}"
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		log.error "Unknown option: $arg"
		usage >&2
		exit 64
		;;
	esac
done

log.requireCommand "go" "Install Go and retry."

target_arch="$(go env GOARCH)"

if [ -z "$output_dir" ]; then
	output_dir="$LITE_NAS_REPO_ROOT/.build/all/linux-${target_arch}"
fi

build.cleanLocalArtifactsOnce
mkdir -p "$output_dir"

log.pushTask "Building deployable binaries for linux/${target_arch}"
"$SCRIPT_DIR/build-auth-service-binary.sh" --output="$output_dir/auth-service"
"$SCRIPT_DIR/build-rbac-service-binary.sh" --output="$output_dir/rbac-service"
"$SCRIPT_DIR/build-system-logging-manager-binary.sh" --output="$output_dir/system-logging-manager"
"$SCRIPT_DIR/build-security-logging-manager-binary.sh" --output="$output_dir/security-logging-manager"
"$SCRIPT_DIR/build-backup-restore-binary.sh" --output="$output_dir/backup-restore"
"$SCRIPT_DIR/build-backup-restore-cli-binary.sh" --output="$output_dir/backup-restore-cli"
"$SCRIPT_DIR/build-system-email-notifier-binary.sh" --output="$output_dir/system-email-notifier"
"$SCRIPT_DIR/build-security-email-notifier-binary.sh" --output="$output_dir/security-email-notifier"
"$SCRIPT_DIR/build-network-metrics-binary.sh" --output="$output_dir/network-metrics"
"$SCRIPT_DIR/build-sensor-monitor-binary.sh" --output="$output_dir/sensor-monitor"
"$SCRIPT_DIR/build-process-metrics-binary.sh" --output="$output_dir/process-metrics"
"$SCRIPT_DIR/build-disk-metrics-binary.sh" --output="$output_dir/disk-metrics"
"$SCRIPT_DIR/build-service-metrics-binary.sh" --output="$output_dir/service-metrics"
"$SCRIPT_DIR/build-system-metrics-binary.sh" --output="$output_dir/system-metrics"
"$SCRIPT_DIR/build-zfs-metrics-binary.sh" --output="$output_dir/zfs-metrics"
"$SCRIPT_DIR/build-system-logging-manager-cli-binary.sh" --output="$output_dir/system-logging-manager-cli"
"$SCRIPT_DIR/build-security-logging-manager-cli-binary.sh" --output="$output_dir/security-logging-manager-cli"
"$SCRIPT_DIR/build-system-metrics-cli-binary.sh" --output="$output_dir/system-metrics-cli"
"$SCRIPT_DIR/build-network-metrics-cli-binary.sh" --output="$output_dir/network-metrics-cli"
"$SCRIPT_DIR/build-zfs-metrics-cli-binary.sh" --output="$output_dir/zfs-metrics-cli"
"$SCRIPT_DIR/build-file-writer-binary.sh" --output="$output_dir/lite-nas-file-writer"
"$SCRIPT_DIR/build-file-service-binary.sh" --output="$output_dir/file-service"
"$SCRIPT_DIR/build-stream-service-binary.sh" --output="$output_dir/stream-service"
"$SCRIPT_DIR/build-resources-monitor-binary.sh" --output="$output_dir/resources-monitor"
"$SCRIPT_DIR/build-litenas-integrity-binary.sh" --output="$output_dir/litenas-integrity"
"$SCRIPT_DIR/build-mount-monitor-binary.sh" --output="$output_dir/mount-monitor"
"$SCRIPT_DIR/build-antivirus-binary.sh" --output="$output_dir/antivirus"
"$SCRIPT_DIR/build-system-service-monitor-binary.sh" --output="$output_dir/system-service-monitor"
"$SCRIPT_DIR/build-service-watchdog-binary.sh" --output="$output_dir/service-watchdog"
"$SCRIPT_DIR/build-services-manager-binary.sh" --output="$output_dir/services-manager"
"$SCRIPT_DIR/build-docker-manager-binary.sh" --output="$output_dir/docker-manager"
"$SCRIPT_DIR/build-zfs-manager-binary.sh" --output="$output_dir/zfs-manager"
"$SCRIPT_DIR/build-users-manager-binary.sh" --output="$output_dir/users-manager"
"$SCRIPT_DIR/build-session-manager-binary.sh" --output="$output_dir/session-manager"
"$SCRIPT_DIR/build-journal-manager-binary.sh" --output="$output_dir/journal-manager"
"$SCRIPT_DIR/build-usb-manager-binary.sh" --output="$output_dir/usb-manager"
"$SCRIPT_DIR/build-log-analysis-binary.sh" --output="$output_dir/log-analysis"
"$SCRIPT_DIR/build-network-security-binary.sh" --output="$output_dir/network-security"
"$SCRIPT_DIR/build-security-automation-binary.sh" --output="$output_dir/security-automation"
"$SCRIPT_DIR/build-operational-safety-automation-binary.sh" --output="$output_dir/operational-safety-automation"
"$SCRIPT_DIR/build-security-automation-cli-binary.sh" --output="$output_dir/security-automation-cli"
"$SCRIPT_DIR/build-web-gateway-binary.sh" --output="$output_dir/web-gateway"
"$SCRIPT_DIR/build-share-managers.sh" --output-dir="$output_dir/share-managers"
log.popTask

log.pushTask "Building admin-panel frontend assets"
"$SCRIPT_DIR/build-admin-panel.sh" --output-dir="$output_dir/admin-panel"
"$SCRIPT_DIR/build-file-explorer.sh" --output-dir="$output_dir/file-explorer"
"$SCRIPT_DIR/build-docker-manager-ui.sh" --output-dir="$output_dir/docker-manager-ui"
"$SCRIPT_DIR/build-network-management.sh" "$output_dir/network-management"
"$SCRIPT_DIR/build-zfs-manager-ui.sh" --output-dir="$output_dir/zfs-manager-ui"
"$SCRIPT_DIR/build-users-manager-ui.sh" --output-dir="$output_dir/users-manager-ui"
"$SCRIPT_DIR/build-security-tasks-ui.sh" --output-dir="$output_dir/security-tasks-ui"
"$SCRIPT_DIR/build-usbguard-ui.sh" --output-dir="$output_dir/usbguard-ui"
"$SCRIPT_DIR/build-backup-restore-ui.sh" --output-dir="$output_dir/backup-restore-ui"
"$SCRIPT_DIR/build-automation-ui.sh" --output-dir="$output_dir/automation-ui"
"$SCRIPT_DIR/build-moments.sh" --output-dir="$output_dir/moments-assets"
log.popTask

log.info "Built deployable artifacts in: $output_dir"
