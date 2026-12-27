#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/containerized-go-service.sh"

package_upgrade=0
network_only=0
case "${1:-}" in
--network-only)
	[[ $# == 1 ]] || exit 2
	network_only=1
	;;
--package-upgrade)
	[[ $# == 1 ]] || exit 2
	package_upgrade=1
	;;
"")
	[[ $# == 0 ]] || exit 2
	;;
*)
	log.error "Usage: postgresql-container.sh [--network-only]"
	exit 2
	;;
esac
sudo.guard.requireRoot "$0"

unit=postgresql-docker.service
container=postgresql18
bundle="$LITE_NAS_REPO_ROOT/configs/optional-containers"
installed_bundle=/usr/libexec/lite-nas/configs/optional-containers
env_file=/etc/lite-nas/postgresql-container.env
archive="$LITE_NAS_REPO_ROOT/postgresql-image.tar"
network_unit=lite-nas-postgresql-network.service

# Install or refresh the bridge independently of the PostgreSQL image and cluster.
install_network() {
	if [[ "$bundle" != "$installed_bundle" ]]; then
		deploy.installExecutable "$bundle/postgresql/network.sh" "$installed_bundle/postgresql/network.sh"
		install -D -m 0644 "$bundle/postgresql/clients.nft" "$installed_bundle/postgresql/clients.nft"
	fi
	install -D -m 0644 "$bundle/postgresql/systemd/$network_unit" "/etc/systemd/system/$network_unit"
	systemctl --no-pager daemon-reload
	if systemctl --no-pager is-active --quiet "$network_unit"; then
		systemctl --no-pager reload "$network_unit"
	fi
}

if ((network_only)); then
	install_network
	systemctl --no-pager enable --now "$network_unit"
	exit 0
fi
if ((package_upgrade)); then
	[[ "$bundle" == "$installed_bundle" && -f "$archive" ]] || exit 1
	if [[ ! -f "$env_file" || ! -f "/etc/systemd/system/$unit" ]]; then
		# Refresh a separately installed bridge without adopting its PostgreSQL service.
		if [[ -f "/etc/systemd/system/$network_unit" ]]; then
			install_network
		fi
		exit 0
	fi
fi

deploy.containerizedGoService.requireTools
docker info >/dev/null
if ((!package_upgrade)) && { systemctl is-active --quiet "$unit" || docker container inspect "$container" >/dev/null 2>&1; }; then
	log.error "Stop the existing $unit and remove any stopped $container container before installing."
	exit 1
fi

if ((!package_upgrade)) && { ! mountpoint -q /var/lib/postgresql-docker ||
	! mountpoint -q /etc/postgresql-docker || [[ ! -s /etc/postgresql-docker/postgresql.conf ]]; }; then
	log.error "Mount the existing PostgreSQL data and configuration datasets before installing."
	exit 1
fi

# Match the existing cluster owner and keep peer authentication's OS name stable.
if ! getent group postgres >/dev/null; then
	groupadd --gid 999 postgres
fi
if [[ "$(getent group postgres | cut -d: -f3)" != 999 ]]; then
	log.error "The postgres group must have GID 999 to match the existing deployment."
	exit 1
fi
if ! id postgres >/dev/null 2>&1; then
	useradd --uid 999 --gid postgres --home-dir /var/lib/postgresql-docker --no-create-home --shell /usr/sbin/nologin postgres
fi
if [[ "$(id -u postgres):$(id -g postgres)" != 999:999 ]]; then
	log.error "The postgres account must have UID:GID 999:999 to match the existing deployment."
	exit 1
fi

tag="$(packageVersion.serviceImageTag)"
image="lite-nas/postgresql:$tag"
previous_image_id="$(docker image inspect --format '{{.Id}}' "$image" 2>/dev/null || true)"
if [[ "$bundle" == "$installed_bundle" ]]; then
	docker load --input "$archive"
else
	docker build --pull --tag lite-nas/lite-nas-base:1.0.0 "$LITE_NAS_REPO_ROOT/docker/lite-nas-base"
	docker build --no-cache --tag "$image" "$LITE_NAS_REPO_ROOT/docker/postgresql"
fi
docker run --rm --pull=never --network=none --read-only --cap-drop=ALL "$image" --version

if [[ "$bundle" != "$installed_bundle" ]]; then
	deploy.installExecutable "$bundle/run-logged.sh" "$installed_bundle/run-logged.sh"
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/aide/aide.conf.d/86_litenas_docker_images" \
		/usr/libexec/lite-nas/configs/etc/aide/aide.conf.d/86_litenas_docker_images
	deploy.installExecutable "$script_dir/refresh-docker-aide-rules.py" /usr/libexec/lite-nas/scripts/deploy/refresh-docker-aide-rules.py
fi
deploy.refreshDockerAideRules
deploy.containerizedGoService.prepareLogTarget root root /var/log/lite-nas /var/log/lite-nas/postgresql-docker.log
deploy.containerizedGoService.installLogAnalysisDropIn \
	"$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/postgresql.json"
deploy.containerizedGoService.activateLogAnalysisForwarding

install -D -m 0644 "$bundle/postgresql/apparmor/postgresql-docker" /etc/apparmor.d/postgresql-docker
apparmor_parser -r -T -W /etc/apparmor.d/postgresql-docker
install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/backup.d/postgresql-container.conf" \
	/etc/lite-nas/backup.d/postgresql-container.conf
slice=system-lite_nas_postgresql.slice
install -D -m 0644 "$bundle/postgresql/systemd/$slice" "/etc/systemd/system/$slice"
install -D -m 0644 "$bundle/postgresql/systemd/$unit" "/etc/systemd/system/$unit"
deploy.containerizedGoService.installEnvironment postgres postgres "$env_file" POSTGRES "$image"
# Create the bridge before PostgreSQL can start or rebind during an upgrade.
install_network
systemctl --no-pager enable --now "$network_unit"
if ((package_upgrade)); then
	systemctl --no-pager try-restart "$unit"
else
	printf 'Installed %s. Start it with systemctl enable --now %s after verifying the migration.\n' "$unit" "$unit"
fi

while IFS= read -r old_image; do
	[[ -n "$old_image" && "$old_image" != "$image" ]] || continue
	if [[ -n "$(docker container ls --all --quiet --filter "ancestor=$old_image")" ]]; then
		log.warn "Keeping obsolete PostgreSQL image $old_image because a container still references it."
		continue
	fi
	if ! docker image rm "$old_image" >/dev/null; then
		log.warn "Could not remove obsolete PostgreSQL image tag $old_image."
	fi
done < <(docker image ls --format '{{.Repository}}:{{.Tag}}' lite-nas/postgresql)

if [[ -n "$previous_image_id" ]] &&
	[[ "$previous_image_id" != "$(docker image inspect --format '{{.Id}}' "$image")" ]] &&
	docker image inspect "$previous_image_id" >/dev/null 2>&1; then
	remaining_tags="$(docker image inspect --format '{{range .RepoTags}}{{println .}}{{end}}' "$previous_image_id")"
	if [[ -z "$remaining_tags" ]]; then
		if [[ -n "$(docker container ls --all --quiet --filter "ancestor=$previous_image_id")" ]]; then
			log.warn "Keeping untagged PostgreSQL image $previous_image_id because a container still references it."
		elif ! docker image rm "$previous_image_id" >/dev/null; then
			log.warn "Could not remove obsolete PostgreSQL image $previous_image_id."
		fi
	fi
fi
