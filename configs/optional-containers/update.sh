#!/usr/bin/env bash
set -euo pipefail
umask 0077

bundle="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
service="${1:-}"
no_restart=0
stage_adoption=0
case "${2:-}" in
"") ;;
--no-restart) no_restart=1 ;;
--stage-adoption) stage_adoption=1 ;;
*) exit 2 ;;
esac
[[ $# -le 2 ]] || exit 2
case "$service" in
tailscale)
	unit=tailscaled.service
	container_name=tailscaled
	entrypoint=/usr/local/sbin/entrypoint.sh
	version_command=(--entrypoint=/usr/sbin/tailscaled)
	runtime_user=0:0
	;;
cloudflared)
	unit=cloudflared-docker.service
	container_name=cloudflared
	entrypoint=/usr/local/bin/cloudflared
	version_command=(--user=65532:65532)
	runtime_user=65532:65532
	;;
*) exit 2 ;;
esac

[[ $EUID == 0 ]]
# Serialize image promotion and the shared AIDE inventory refresh.
exec 9>/run/lock/lite-nas-optional-update.lock
flock 9

archive="${LITE_NAS_TUNNEL_ARCHIVE:-}"
image="lite-nas/$service"
read -r version <"$bundle/image-version"
if [[ ! "$version" =~ ^[0-9][A-Za-z0-9_.-]{0,117}$ ]]; then
	echo "Invalid LiteNAS image version: $version" >&2
	exit 1
fi
env_file="/etc/lite-nas/$service-container.env"
selected=""
if ((stage_adoption)); then
	[[ ! -e "$env_file" ]]
else
	selected="$(sed -n 's/^SERVICE_IMAGE=//p' "$env_file")"
fi
previous=""
if ((!stage_adoption)) && [[ -z "$selected" ]] && systemctl is-active --quiet "$unit"; then
	# Recover the image selection for units installed before SERVICE_IMAGE.
	selected="$(docker container inspect --format '{{.Image}}' "$container_name")"
fi
if [[ -n "$selected" ]]; then
	previous="$(docker image inspect --format '{{.Id}}' "$selected" 2>/dev/null || true)"
fi
production="$image:$version"
if [[ -n "$previous" && -z "$archive" ]]; then
	production="$image:$version-updated"
fi
candidate="$image:$version-candidate"
rollback="$image:$version-rollback"
previous_target=""
active=0
container=""
promoted=0
state_backup=""
old_tailscale_ip=""
pending_env=""

# Change only the selected image, leaving account and network settings intact.
select_image() {
	pending_env="$(mktemp "$env_file.XXXXXX")" || return 1
	{
		sed '/^SERVICE_IMAGE=/d' "$env_file" &&
			printf 'SERVICE_IMAGE=%s\n' "$1"
	} >"$pending_env" || return 1
	mv -f "$pending_env" "$env_file" || return 1
	pending_env=""
}

# Discard staging artifacts. On activation failure restore the previous image
# and, if captured while the daemon was stopped, its pre-update node identity.
cleanup() {
	local status=$?
	trap - EXIT
	if ((status != 0 && promoted)); then
		echo "Activation of $unit failed. Restoring the previous deployment." >&2
		if ((!active)) || systemctl stop "$unit"; then
			if [[ -n "$previous_target" ]]; then
				docker tag "$previous_target" "$production" || true
			else
				docker image rm "$production" || true
			fi
			if [[ -n "$state_backup" ]] && ! docker container inspect tailscaled >/dev/null 2>&1; then
				if mv -f "$state_backup" /var/lib/tailscale/tailscaled.state; then
					state_backup=""
				fi
			fi
			if select_image "$selected" && ((active)); then
				systemctl reset-failed "$unit" || true
				systemctl start "$unit" || true
			fi
		fi
		if [[ -n "$state_backup" ]]; then
			echo "Pre-update Tailscale state retained at $state_backup." >&2
			state_backup=""
		fi
	fi
	[[ -z "$pending_env" ]] || rm -f "$pending_env"
	[[ -z "$container" ]] || docker rm -f "$container" >/dev/null || true
	[[ -z "$state_backup" ]] || rm -f "$state_backup"
	docker image rm "$candidate" >/dev/null 2>&1 || true
	if [[ -d /etc/aide/aide.conf.d ]]; then
		python3 "$bundle/../../scripts/deploy/refresh-docker-aide-rules.py" || status=1
	fi
	exit "$status"
}

cleanup_obsolete_images() {
	local tagged_image current_id remaining_tags
	while IFS= read -r tagged_image; do
		[[ -n "$tagged_image" && "$tagged_image" != "$production" ]] || continue
		if [[ -n "$(docker container ls --all --quiet --filter "ancestor=$tagged_image")" ]]; then
			echo "Keeping $tagged_image because a container still references it." >&2
			continue
		fi
		if ! docker image rm "$tagged_image" >/dev/null; then
			echo "Could not remove obsolete image tag $tagged_image." >&2
		fi
	done < <(docker image ls --format '{{.Repository}}:{{.Tag}}' "$image")

	[[ -n "$previous" ]] || return 0
	current_id="$(docker image inspect --format '{{.Id}}' "$production")"
	[[ "$previous" != "$current_id" ]] || return 0
	docker image inspect "$previous" >/dev/null 2>&1 || return 0
	remaining_tags="$(docker image inspect --format '{{range .RepoTags}}{{println .}}{{end}}' "$previous")"
	[[ -z "$remaining_tags" ]] || return 0
	if [[ -n "$(docker container ls --all --quiet --filter "ancestor=$previous")" ]]; then
		echo "Keeping untagged image $previous because a container still references it." >&2
	elif ! docker image rm "$previous" >/dev/null; then
		echo "Could not remove obsolete image $previous." >&2
	fi
}

trap cleanup EXIT
trap 'exit 143' TERM
trap 'exit 130' INT

if [[ -n "$archive" ]]; then
	# Debian deployments use the package version even on an offline host.
	docker load --input "$archive"
	docker tag "$production" "$candidate"
else
	# Stage a clean OS every time. The installer receives code only, with no host
	# mounts, container socket, runtime state, credentials, or network privileges.
	docker pull ubuntu:26.04
	container="$(docker create --user=0:0 --security-opt=no-new-privileges \
		--entrypoint=/bin/bash ubuntu:26.04 /tmp/install-lite-nas-image.sh "$service")"
	docker cp "$bundle/install-image.sh" "$container:/tmp/install-lite-nas-image.sh"
	if [[ "$service" == tailscale ]]; then
		docker cp "$bundle/tailscale/image" "$container:/tmp/litenas-image"
	fi
	docker start --attach "$container"
	[[ "$(docker inspect --format '{{.State.ExitCode}}' "$container")" == 0 ]]
	docker commit --change "ENTRYPOINT [\"$entrypoint\"]" --change 'CMD []' \
		--change "USER $runtime_user" --change 'WORKDIR /' "$container" "$candidate"
fi

probe=(--rm --pull=never --network=none --read-only --cap-drop=ALL --security-opt=no-new-privileges)
docker run "${probe[@]}" "${version_command[@]}" "$candidate" --version
if [[ "$service" == tailscale ]]; then
	docker run "${probe[@]}" --user=0:0 --cap-add=NET_ADMIN --entrypoint=/bin/bash "$candidate" -ec '
		{
			echo "define HOST_IP = 172.30.77.1"
			cat /etc/nftables.d/{00-definitions,10-filter,20-nat}.nft
		} | nft -f -
		nft list table inet ts_container_filter
		nft list table ip ts_container_nat'
fi

# Leave the standalone unit running while the replacement is built and tested.
if ((stage_adoption)); then
	docker tag "$candidate" "$production"
	exit 0
fi
systemctl is-active --quiet "$unit" && active=1
if ((no_restart && active)); then
	exit 0
fi
previous_target="$(docker image inspect --format '{{.Id}}' "$production" 2>/dev/null || true)"
if [[ -n "$previous" ]]; then
	docker tag "$previous" "$rollback"
fi
if ((active)); then
	if [[ "$service" == tailscale ]]; then
		old_tailscale_ip="$(timeout 5s docker exec tailscaled tailscale ip -4 2>/dev/null || true)"
	fi
	systemctl stop "$unit"
fi
promoted=1
if [[ "$service" == tailscale && -f /var/lib/tailscale/tailscaled.state ]]; then
	state_backup="$(mktemp /var/lib/tailscale/.pre-update.XXXXXX)"
	if ! cp -a /var/lib/tailscale/tailscaled.state "$state_backup"; then
		rm -f "$state_backup"
		state_backup=""
		exit 1
	fi
fi
candidate_id="$(docker image inspect --format '{{.Id}}' "$candidate")"
docker tag "$candidate" "$production"
select_image "$production"
# Promotion stages even an unconfigured tunnel. Only a running unit is restarted.
if ((!active)); then
	cleanup_obsolete_images
	exit 0
fi
systemctl start "$unit"
if [[ "$service" == cloudflared ]]; then
	"$bundle/cloudflared/wait-online.sh"
elif [[ -n "$old_tailscale_ip" ]]; then
	timeout 60s docker exec tailscaled tailscale wait
	[[ "$(timeout 5s docker exec tailscaled tailscale ip -4)" == "$old_tailscale_ip" ]]
fi
if [[ "$(docker container inspect --format '{{.Image}}' "$container_name")" != "$candidate_id" ]]; then
	echo "The unit did not start the candidate image. Rerun the optional installer to refresh the service definition." >&2
	exit 1
fi

systemctl is-active --quiet "$unit"
cleanup_obsolete_images
