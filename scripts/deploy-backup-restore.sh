#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/backup-restore.sh"

sudo.guard.requireRoot "scripts/deploy-backup-restore.sh"
for tool in go install systemctl apparmor_parser touch chown chmod mktemp rm ln; do
	log.requireCommand "$tool" "Install the required system tooling and retry."
done

build_dir="$(mktemp -d)"
trap 'rm -rf "$build_dir"' EXIT
"$SCRIPT_DIR/build-backup-restore-binary.sh" "--output=$build_dir/backup-restore"
"$SCRIPT_DIR/build-backup-restore-cli-binary.sh" "--output=$build_dir/backup-restore-cli"

deploy.backupRestore.deploy "$build_dir/backup-restore" 0
deploy.installExecutable "$build_dir/backup-restore-cli" /usr/libexec/lite-nas/backup-restore-cli root root
ln -sfn /usr/libexec/lite-nas/backup-restore-cli /usr/bin/backup-restore-cli
apparmor_parser -r /etc/apparmor.d/usr.libexec.lite-nas.backup-restore-cli
deploy.containerizedGoService.activateLogAnalysisForwarding
systemctl restart nats-server.service
deploy.enableAndRefreshService lite-nas-backup-restore.service
