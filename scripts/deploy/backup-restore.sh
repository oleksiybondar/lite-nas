#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/containerized-go-service.sh"

deploy.backupRestore.requireTools() {
	deploy.containerizedGoService.requireTools || return 1
	local tool
	for tool in systemctl systemd-tmpfiles; do
		log.requireCommand "$tool" "Install the required system tooling and retry." || return 1
	done
}

# Keep accepting old archives that include the retired host-executable profile.
deploy.backupRestore.allowLegacyProfileSnapshot() {
	local spec="$1"
	local legacy_path='path=/etc/apparmor.d/usr.libexec.lite-nas.backup-restore'
	if awk -v legacy_path="$legacy_path" '
		/^\[/ { legacy = 0 }
		$0 == legacy_path { selected = legacy = 1 }
		legacy && /^optional=/ { optional = 1 }
		END { exit !(selected && !optional) }
	' "$spec"; then
		sed -i '/^path=\/etc\/apparmor\.d\/usr\.libexec\.lite-nas\.backup-restore$/a optional=true' "$spec"
	fi
}

deploy.backupRestore.deploy() {
	local binary="$1" should_start="${2:-1}" archive="${3:-}"
	local name=backup-restore image=lite-nas/backup-restore:local
	local unit=lite-nas-backup-restore.service profile=lite-nas-backup-restore-container
	local source_etc="$LITE_NAS_REPO_ROOT/configs/etc"
	local legacy_profile=/usr/libexec/lite-nas/backup-restore
	local uid gid

	deploy.backupRestore.requireTools || return 1
	deploy.containerizedGoService.installImage "$binary" "$image" \
		"$LITE_NAS_REPO_ROOT/docker/$name/Dockerfile" "$name" "$archive" || return 1
	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] && deploy.hasUsableSystemd &&
		systemctl cat "$unit" >/dev/null 2>&1; then
		systemctl stop "$unit" || return 1
	fi
	install -d -o root -g root -m 0700 /var/lib/lite-nas/backup || return 1
	"$LITE_NAS_REPO_ROOT/scripts/deploy-configs.sh" --no-restart || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-auth-token-certificates.sh" --if-missing || return 1
	install -D -o root -g root -m 0644 "$source_etc/tmpfiles.d/lite-nas-backup-restore.conf" \
		/etc/tmpfiles.d/lite-nas-backup-restore.conf || return 1
	deploy.installMergedConfig "$source_etc/lite-nas/backup.d/$name.conf" \
		"/etc/lite-nas/backup.d/$name.conf" root root || return 1
	deploy.backupRestore.allowLegacyProfileSnapshot /etc/lite-nas/backup.d/apparmor.conf || return 1

	# Restore preserves the ownership of host files and applies UFW on the host network.
	uid="$(id -u root)" && gid="$(id -g root)" || return 1
	if [[ "$uid" != 0 || ! "$gid" =~ ^[0-9]+$ ]]; then
		log.error "Invalid host root UID or primary GID for backup and restore."
		return 1
	fi
	printf 'BACKUP_RESTORE_UID=%s\nBACKUP_RESTORE_GID=%s\nBACKUP_RESTORE_IMAGE=%s\n' "$uid" "$gid" "$image" |
		install -D -o root -g root -m 0600 /dev/stdin /etc/lite-nas/backup-restore.env || return 1
	deploy.containerizedGoService.prepareLogTarget root root /var/log/lite-nas /var/log/lite-nas/backup-restore.log || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn \
		"$source_etc/lite-nas/log-analysis/rules.d/$name.json" || return 1
	deploy.containerizedGoService.installProfile "$profile" || return 1
	deploy.containerizedGoService.removeLegacyProfile \
		/etc/apparmor.d/usr.libexec.lite-nas.backup-restore "$legacy_profile" || return 1
	deploy.containerizedGoService.removeHostBinary "$legacy_profile" || return 1
	install -D -o root -g root -m 0644 "$source_etc/systemd/system/$unit" "/etc/systemd/system/$unit" || return 1
	if [ "$should_start" = 1 ]; then
		deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
		deploy.enableAndRefreshService "$unit" || return 1
	fi
}
