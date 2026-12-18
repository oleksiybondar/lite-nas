#!/usr/bin/env bash

JOURNAL_DEPLOY_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$JOURNAL_DEPLOY_DIR/containerized-go-service.sh"

deploy.journalManager.requireTools() {
	deploy.containerizedGoService.requireTools || return 1
	local tool
	for tool in groupadd useradd usermod systemctl; do
		log.requireCommand "$tool" "Install the required system tooling." || return 1
	done
}

# Supply sudo with only the root and runtime identities needed inside the image.
deploy.journalManager.installIdentity() {
	local account="$1" uid gid
	uid="$(id -u "$account")" || return 1
	gid="$(id -g "$account")" || return 1
	[[ "$uid" =~ ^[0-9]+$ && "$gid" =~ ^[0-9]+$ && "$uid" -ne 0 ]] || return 1
	deploy.installGeneratedFile /etc/lite-nas/journal-manager.passwd 0644 \
		printf 'root:x:0:0:root:/root:/usr/sbin/nologin\n%s:x:%s:%s:LiteNAS Journal Manager:/nonexistent:/usr/sbin/nologin\n' \
		"$account" "$uid" "$gid"
}

deploy.journalManager.deploy() {
	local binary="$1" should_start="${2:-1}" archive="${3:-}"
	local account=lite-nas-journal-manager image
	image="lite-nas/journal-manager:$(packageVersion.serviceImageTag)" || return 1
	local config=/etc/lite-nas/journal-manager.conf unit=lite-nas-journal-manager.service

	if ! getent group lite-nas >/dev/null; then groupadd --system lite-nas || return 1; fi
	if ! getent group "$account" >/dev/null; then groupadd --system "$account" || return 1; fi
	if ! id "$account" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid "$account" "$account" || return 1
	else
		usermod --gid "$account" "$account" || return 1
	fi
	"$LITE_NAS_REPO_ROOT/scripts/rotate-nats-certificates.sh" --if-missing --user "$account" || return 1
	"$LITE_NAS_REPO_ROOT/scripts/rotate-auth-token-certificates.sh" --if-missing || return 1
	deploy.installMergedConfig "$LITE_NAS_REPO_ROOT/configs$config" "$config" "$account" lite-nas || return 1
	deploy.containerizedGoService.setConfigValue "$config" messaging url \
		tls://lite-nas-nats-operational:4222 tls://127.0.0.1:4222 || return 1
	deploy.containerizedGoService.setConfigValue "$config" logging file_path /var/log/journal-manager.log \
		/var/log/lite-nas/journal-manager.log || return 1
	deploy.containerizedGoService.prepareLogTarget "$account" "$account" /var/log/lite-nas /var/log/lite-nas/journal-manager.log || return 1
	deploy.containerizedGoService.installEnvironment "$account" "$account" /etc/lite-nas/journal-manager.env \
		JOURNAL "$image" lite-nas systemd-journal || return 1
	deploy.journalManager.installIdentity "$account" || return 1
	deploy.containerizedGoService.installImage "$binary" "$image" \
		"$LITE_NAS_REPO_ROOT/docker/journal-manager/Dockerfile" journal-manager "$archive" || return 1
	deploy.containerizedGoService.installProfile lite-nas-journal-manager || return 1
	deploy.containerizedGoService.installLogAnalysisDropIn \
		"$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/journal-manager.json" || return 1

	if [ "${LITE_NAS_PACKAGE_VALIDATE:-0}" != 1 ] && deploy.hasUsableSystemd &&
		systemctl cat "$unit" >/dev/null 2>&1; then
		systemctl stop "$unit" || return 1
	fi
	deploy.containerizedGoService.removeLegacyProfile /etc/apparmor.d/usr.libexec.lite-nas.journal-manager \
		/usr/libexec/lite-nas/journal-manager || return 1
	deploy.containerizedGoService.removeHostBinary /usr/libexec/lite-nas/journal-manager || return 1
	deploy.containerizedGoService.removeHostFile /etc/sudoers.d/lite-nas-journal-manager || return 1
	deploy.containerizedGoService.installResourceSlice journal-manager /etc/systemd/system || return 1
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/$unit" "/etc/systemd/system/$unit" || return 1
	if [ "$should_start" = 1 ]; then
		deploy.enableAndRefreshService "$unit" || return 1
		deploy.containerizedGoService.activateLogAnalysisForwarding || return 1
	fi
}
