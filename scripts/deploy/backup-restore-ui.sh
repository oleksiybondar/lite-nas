#!/usr/bin/env bash

DEPLOY_HELPER_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$DEPLOY_HELPER_DIR/../helpers/common.sh"

# Installs the standalone Backup and Restore UI under the shared Nginx same-origin mount.
deploy.backupRestoreUI.deploy() {
	local assets_source="$1"
	local target=/usr/share/lite-nas/backup-restore
	local snippet_target=/usr/share/lite-nas/backup-restore/nginx/backup-restore.conf
	local snippet_source="$LITE_NAS_REPO_ROOT/apps/backup-restore/nginx/backup-restore.conf"
	if [ ! -f "$assets_source/index.html" ] || [ ! -d "$assets_source/assets" ]; then
		log.error "Missing Backup and Restore Vite assets in: $assets_source"
		return 1
	fi
	install -d -m 0755 /usr/share/lite-nas /usr/share/lite-nas/nginx
	rm -rf -- "$target"
	install -d -m 0755 "$target"
	cp -R "$assets_source/." "$target/"
	find "$target" -type d -exec chmod 0755 {} +
	find "$target" -type f -exec chmod 0644 {} +
	install -D -m 0644 "$snippet_source" "$snippet_target"
	ln -sfn "$snippet_target" /usr/share/lite-nas/nginx/backup-restore.conf
}
