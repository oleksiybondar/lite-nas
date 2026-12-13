#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/helpers/common.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/lite-nas.sh"

sudo.guard.requireRoot "scripts/install-infrastructure-containers.sh"
log.requireCommand apt-get "Install on a Debian or Ubuntu host with apt-get."
log.requireCommand docker "Install Docker before migrating NATS and Postfix."
"$SCRIPT_DIR/install-runtime-dependencies.sh"
"$SCRIPT_DIR/deploy-configs.sh" --no-restart
deploy.postfix.installConfig
"$SCRIPT_DIR/rotate-nats-certificates.sh" --if-missing --no-restart

# Build and validate both images before stopping either host service.
docker build --tag lite-nas/lite-nas-base:1.0.0 --file "$LITE_NAS_REPO_ROOT/docker/lite-nas-base/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/lite-nas-base"
docker build --tag "lite-nas/nats:$(packageVersion.serviceImageTag)" --file "$LITE_NAS_REPO_ROOT/docker/nats/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/nats"
docker build --tag "lite-nas/postfix:$(packageVersion.serviceImageTag)" --file "$LITE_NAS_REPO_ROOT/docker/postfix/Dockerfile" "$LITE_NAS_REPO_ROOT/docker/postfix"
deploy.infrastructure.validateNatsConfig 0:0
docker run --rm --network none --userns host --user 0:0 \
	--volume /etc/postfix:/etc/postfix:ro \
	--entrypoint /usr/sbin/postconf "lite-nas/postfix:$(packageVersion.serviceImageTag)" -n >/dev/null

# Removing packages preserves their conffiles and queue state for the mounts.
installed_packages=()
for package in nats-server postfix; do
	if dpkg-query -W -f='${db:Status-Abbrev}' "$package" 2>/dev/null | grep -q '^ii'; then
		installed_packages+=("$package")
	fi
done
if [ "${#installed_packages[@]}" -gt 0 ]; then
	deploy.hostContainerCleanup.validateRemovalPlan "${installed_packages[@]}"
	systemctl stop nats-server.service postfix.service 2>/dev/null || true
	deploy.hostContainerCleanup.executeRemoval "${installed_packages[@]}"
fi

deploy.liteNAS.bootstrap 1
