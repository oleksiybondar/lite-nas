#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

readonly LITE_NAS_ZFS_METRICS_SERVICE_NAME="${LITE_NAS_ZFS_METRICS_SERVICE_NAME:-lite-nas-zfs-metrics}"
readonly LITE_NAS_ZFS_METRICS_RUNTIME_USER="${LITE_NAS_ZFS_METRICS_RUNTIME_USER:-lite-nas-zfs-metrics}"
readonly LITE_NAS_ZFS_METRICS_RUNTIME_GROUP="${LITE_NAS_ZFS_METRICS_RUNTIME_GROUP:-$LITE_NAS_ZFS_METRICS_RUNTIME_USER}"
readonly LITE_NAS_ZFS_METRICS_BINARY_TARGET="${LITE_NAS_ZFS_METRICS_BINARY_TARGET:-/usr/libexec/lite-nas/zfs-metrics}"
readonly LITE_NAS_ZFS_METRICS_CONFIG_GROUP="${LITE_NAS_GROUP:-lite-nas}"
readonly LITE_NAS_ZFS_METRICS_CONFIG_DIR="${LITE_NAS_CONFIG_DIR:-/etc/lite-nas}"
readonly LITE_NAS_ZFS_METRICS_CONFIG_SOURCE="${LITE_NAS_ZFS_METRICS_CONFIG_SOURCE:-$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/zfs-metrics.conf}"
readonly LITE_NAS_ZFS_METRICS_CONFIG_TARGET="${LITE_NAS_ZFS_METRICS_CONFIG_TARGET:-$LITE_NAS_ZFS_METRICS_CONFIG_DIR/zfs-metrics.conf}"
readonly LITE_NAS_ZFS_METRICS_UNIT_TEMPLATE="${LITE_NAS_ZFS_METRICS_UNIT_TEMPLATE:-$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-zfs-metrics.service}"
readonly LITE_NAS_ZFS_METRICS_UNIT_TARGET="${LITE_NAS_ZFS_METRICS_UNIT_TARGET:-/etc/systemd/system/lite-nas-zfs-metrics.service}"
readonly LITE_NAS_ZFS_METRICS_LOG_DIR="${LITE_NAS_ZFS_METRICS_LOG_DIR:-/var/log/lite-nas}"
readonly LITE_NAS_ZFS_METRICS_LOG_FILE="${LITE_NAS_ZFS_METRICS_LOG_FILE:-$LITE_NAS_ZFS_METRICS_LOG_DIR/zfs-metrics.log}"
readonly LITE_NAS_ZFS_METRICS_OLD_CONTAINER_LOG_FILE="/var/log/container-logs/lite-nas-zfs-metrics/zfs-metrics.log"
readonly LITE_NAS_ZFS_METRICS_CERT_DIR="${LITE_NAS_ZFS_METRICS_CERT_DIR:-/etc/lite-nas/certificates/transport/lite-nas-zfs-metrics}"
readonly LITE_NAS_ZFS_METRICS_IMAGE="${LITE_NAS_ZFS_METRICS_IMAGE:-lite-nas/zfs-metrics:$(packageVersion.serviceImageTag)}"
readonly LITE_NAS_ZFS_METRICS_ENV_FILE="${LITE_NAS_ZFS_METRICS_ENV_FILE:-/etc/lite-nas/zfs-metrics.env}"
readonly LITE_NAS_ZFS_METRICS_PROFILE="usr.libexec.lite-nas.zfs-metrics"

deploy.zfsMetrics.requireTools() {
	local tool
	local tools=(docker getent groupadd install chmod chown id useradd usermod systemctl realpath setfacl apparmor_parser mktemp cut rm)
	for tool in "${tools[@]}"; do
		log.requireCommand "$tool" "Install the required system tooling and retry."
	done
	log.requireCommand "bash" "Install bash and retry."
}

deploy.zfsMetrics.ensureGroup() {
	local group_name="$1"
	if getent group "$group_name" >/dev/null 2>&1; then
		return 0
	fi
	groupadd --system "$group_name"
}

deploy.zfsMetrics.ensureRuntimeUser() {
	deploy.zfsMetrics.ensureGroup "$LITE_NAS_ZFS_METRICS_CONFIG_GROUP"
	deploy.zfsMetrics.ensureGroup "$LITE_NAS_ZFS_METRICS_RUNTIME_GROUP"
	if ! id "$LITE_NAS_ZFS_METRICS_RUNTIME_USER" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin \
			--gid "$LITE_NAS_ZFS_METRICS_RUNTIME_GROUP" \
			--groups "$LITE_NAS_ZFS_METRICS_CONFIG_GROUP" \
			"$LITE_NAS_ZFS_METRICS_RUNTIME_USER"
		return 0
	fi

	usermod \
		--gid "$LITE_NAS_ZFS_METRICS_RUNTIME_GROUP" \
		--append \
		--groups "$LITE_NAS_ZFS_METRICS_CONFIG_GROUP" \
		"$LITE_NAS_ZFS_METRICS_RUNTIME_USER"
}

deploy.zfsMetrics.ensureMessagingCertificates() {
	if [ -f "$LITE_NAS_ZFS_METRICS_CERT_DIR/client.crt" ] && [ -f "$LITE_NAS_ZFS_METRICS_CERT_DIR/client.key" ]; then
		return 0
	fi

	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing --user "$LITE_NAS_ZFS_METRICS_RUNTIME_USER"
}

deploy.zfsMetrics.installConfig() {
	if [ ! -f "$LITE_NAS_ZFS_METRICS_CONFIG_SOURCE" ]; then
		log.error "Missing zfs-metrics config source: $LITE_NAS_ZFS_METRICS_CONFIG_SOURCE"
		exit 1
	fi

	install -d -m 0711 -o root -g "$LITE_NAS_ZFS_METRICS_CONFIG_GROUP" "$LITE_NAS_ZFS_METRICS_CONFIG_DIR"
	deploy.installMergedConfig "$LITE_NAS_ZFS_METRICS_CONFIG_SOURCE" "$LITE_NAS_ZFS_METRICS_CONFIG_TARGET" "$LITE_NAS_ZFS_METRICS_RUNTIME_USER" "$LITE_NAS_ZFS_METRICS_CONFIG_GROUP" || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_ZFS_METRICS_CONFIG_TARGET" messaging url \
		tls://lite-nas-nats:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$LITE_NAS_ZFS_METRICS_CONFIG_TARGET" logging file_path \
		/var/log/zfs-metrics.log /var/log/lite-nas/zfs-metrics.log || return 1
	chown "$LITE_NAS_ZFS_METRICS_RUNTIME_USER:$LITE_NAS_ZFS_METRICS_CONFIG_GROUP" "$LITE_NAS_ZFS_METRICS_CONFIG_TARGET" &&
		chmod 0640 "$LITE_NAS_ZFS_METRICS_CONFIG_TARGET"
}

deploy.zfsMetrics.installLogTarget() {
	local uid gid
	uid="$(id -u "$LITE_NAS_ZFS_METRICS_RUNTIME_USER")" && gid="$(id -g "$LITE_NAS_ZFS_METRICS_RUNTIME_USER")" || return 1
	if [ -L "$LITE_NAS_ZFS_METRICS_LOG_DIR" ] || { [ -e "$LITE_NAS_ZFS_METRICS_LOG_DIR" ] && [ ! -d "$LITE_NAS_ZFS_METRICS_LOG_DIR" ]; }; then
		log.error "Expected the LiteNAS log directory: $LITE_NAS_ZFS_METRICS_LOG_DIR"
		return 1
	fi
	install -d -m 0751 -o root -g lite-nas "$LITE_NAS_ZFS_METRICS_LOG_DIR" || return 1
	if [ -L "$LITE_NAS_ZFS_METRICS_LOG_FILE" ] || { [ -e "$LITE_NAS_ZFS_METRICS_LOG_FILE" ] && [ ! -f "$LITE_NAS_ZFS_METRICS_LOG_FILE" ]; }; then
		log.error "Expected a regular LiteNAS log file: $LITE_NAS_ZFS_METRICS_LOG_FILE"
		return 1
	fi
	if [ ! -e "$LITE_NAS_ZFS_METRICS_LOG_FILE" ]; then
		if [ -f "$LITE_NAS_ZFS_METRICS_OLD_CONTAINER_LOG_FILE" ]; then
			install -m 0640 -o "$uid" -g "$gid" "$LITE_NAS_ZFS_METRICS_OLD_CONTAINER_LOG_FILE" "$LITE_NAS_ZFS_METRICS_LOG_FILE" || return 1
		else
			install -m 0640 -o "$uid" -g "$gid" /dev/null "$LITE_NAS_ZFS_METRICS_LOG_FILE" || return 1
		fi
	fi
	chown "$uid:$gid" "$LITE_NAS_ZFS_METRICS_LOG_FILE" && chmod 0640 "$LITE_NAS_ZFS_METRICS_LOG_FILE" || return 1
	if getent passwd syslog >/dev/null; then
		setfacl -m u:syslog:x "$LITE_NAS_ZFS_METRICS_LOG_DIR" &&
			setfacl -m u:syslog:r "$LITE_NAS_ZFS_METRICS_LOG_FILE" || return 1
	fi
}

deploy.zfsMetrics.installEnvironment() {
	local uid gid config_gid identity
	uid="$(id -u "$LITE_NAS_ZFS_METRICS_RUNTIME_USER")" && gid="$(id -g "$LITE_NAS_ZFS_METRICS_RUNTIME_USER")" || return 1
	config_gid="$(getent group "$LITE_NAS_ZFS_METRICS_CONFIG_GROUP" | cut -d: -f3)" || return 1
	for identity in "$uid" "$gid" "$config_gid"; do
		if [[ ! "$identity" =~ ^[0-9]+$ ]]; then
			log.error "Invalid host group or user ID for ZFS Metrics."
			return 1
		fi
	done
	if [ "$uid" -eq 0 ]; then
		log.error "ZFS Metrics must use an unprivileged host UID."
		return 1
	fi
	deploy.installGeneratedFile "$LITE_NAS_ZFS_METRICS_ENV_FILE" 0600 \
		printf 'ZFS_METRICS_UID=%s\nZFS_METRICS_GID=%s\nZFS_METRICS_LITE_NAS_GID=%s\nZFS_METRICS_IMAGE=%s\n' \
		"$uid" "$gid" "$config_gid" "$LITE_NAS_ZFS_METRICS_IMAGE" || return 1
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/zfs-metrics.conf container-identity "$LITE_NAS_ZFS_METRICS_ENV_FILE" || return 1
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/systemd.conf zfs-metrics-container "$LITE_NAS_ZFS_METRICS_UNIT_TARGET" || return 1
	deploy.infrastructure.backupPath /etc/lite-nas/backup.d/apparmor.conf zfs-metrics-container "/etc/apparmor.d/$LITE_NAS_ZFS_METRICS_PROFILE" || return 1
}

deploy.zfsMetrics.ensureZfsDevice() {
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" = 1 ]; then
		return 0
	fi
	if [ ! -c /dev/zfs ]; then
		log.requireCommand modprobe "Install kmod to load the host ZFS module."
		modprobe zfs || return 1
	fi
	if [ ! -c /dev/zfs ]; then
		log.error "ZFS Metrics requires the host /dev/zfs device."
		return 1
	fi
	return 0
}

deploy.zfsMetrics.installImage() {
	local binary="$1" image_archive="$2" build_dir
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" = 1 ]; then
		[ -z "$image_archive" ] || [ -f "$image_archive" ] || {
			log.error "Missing ZFS Metrics image archive: $image_archive"
			return 1
		}
		return 0
	fi
	if [ -n "$image_archive" ]; then
		[ -f "$image_archive" ] || {
			log.error "Missing ZFS Metrics image archive: $image_archive"
			return 1
		}
		docker load "--input=$image_archive" || return 1
	else
		[ -f "$binary" ] || {
			log.error "Missing zfs-metrics binary: $binary"
			return 1
		}
		build_dir="$(mktemp -d)" || return 1
		if ! install -m 0755 -- "$binary" "$build_dir/zfs-metrics" ||
			! docker build --tag lite-nas/lite-nas-base:1.0.0 --file "$LITE_NAS_REPO_ROOT/docker/lite-nas-base/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/lite-nas-base" ||
			! docker build --tag lite-nas/lite-nas-zfs:1.0.0 --file "$LITE_NAS_REPO_ROOT/docker/lite-nas-zfs/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/lite-nas-zfs" ||
			! docker build --tag "$LITE_NAS_ZFS_METRICS_IMAGE" --file "$LITE_NAS_REPO_ROOT/docker/zfs-metrics/Dockerfile" "$build_dir"; then
			rm -rf "$build_dir"
			return 1
		fi
		rm -rf "$build_dir"
	fi
	deploy.refreshDockerAideRules || return 1
}

deploy.zfsMetrics.installUnitFile() {
	if [ ! -f "$LITE_NAS_ZFS_METRICS_UNIT_TEMPLATE" ]; then
		log.error "Missing zfs-metrics systemd unit template: $LITE_NAS_ZFS_METRICS_UNIT_TEMPLATE"
		exit 1
	fi
	deploy.containerizedGoService.installResourceSlice zfs-metrics "${LITE_NAS_ZFS_METRICS_UNIT_TARGET%/*}" || return 1
	install -D -m 0644 "$LITE_NAS_ZFS_METRICS_UNIT_TEMPLATE" "$LITE_NAS_ZFS_METRICS_UNIT_TARGET"
}

deploy.zfsMetrics.enableAndStart() {
	deploy.enableAndRefreshService "$LITE_NAS_ZFS_METRICS_SERVICE_NAME.service"
}

deploy.zfsMetrics.deploy() {
	local source_binary="$1"
	local should_start="${2:-1}"
	local image_archive="${3:-${LITE_NAS_ZFS_METRICS_IMAGE_ARCHIVE:-}}"
	local profile_source="$LITE_NAS_REPO_ROOT/configs/etc/apparmor.d/$LITE_NAS_ZFS_METRICS_PROFILE"
	local profile_target="/etc/apparmor.d/$LITE_NAS_ZFS_METRICS_PROFILE"
	local cache_dir

	deploy.zfsMetrics.ensureZfsDevice || return 1
	deploy.zfsMetrics.ensureRuntimeUser
	deploy.zfsMetrics.ensureMessagingCertificates
	deploy.zfsMetrics.installConfig
	if ! grep -Fxq 'output=file' "$LITE_NAS_ZFS_METRICS_CONFIG_TARGET" ||
		! grep -Fxq 'file_path=/var/log/zfs-metrics.log' "$LITE_NAS_ZFS_METRICS_CONFIG_TARGET"; then
		log.error "ZFS Metrics logging must use its mounted container log file."
		return 1
	fi
	deploy.zfsMetrics.installLogTarget
	deploy.zfsMetrics.installEnvironment
	deploy.zfsMetrics.installUnitFile
	deploy.zfsMetrics.installImage "$source_binary" "$image_archive" || return 1
	cache_dir="$(mktemp -d)" || return 1
	if ! install -D -m 0644 -- "$profile_source" "$profile_target"; then
		rm -rf "$cache_dir"
		return 1
	fi
	if ! apparmor_parser -Q -W -L "$cache_dir" -I /etc/apparmor.d "$profile_target"; then
		rm -rf "$cache_dir"
		return 1
	fi
	rm -rf "$cache_dir"
	if [ "$should_start" = 1 ] && [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ]; then
		apparmor_parser -r -I /etc/apparmor.d "$profile_target" || return 1
	fi
	deploy.containerizedGoService.removeHostBinary "$LITE_NAS_ZFS_METRICS_BINARY_TARGET" || return 1

	if [ "$should_start" = "1" ]; then
		deploy.zfsMetrics.enableAndStart
		return 0
	fi

	log.info "Skipping zfs-metrics enable/start."
}
