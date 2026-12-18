#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/containerized-go-service.sh"

usage() {
	cat <<'USAGE'
Usage: optional-container.sh cloudflared HOST_UPLINK
       optional-container.sh tailscale HOST_UPLINK HOST_IPV4
       optional-container.sh --preserve-config [--no-restart] {cloudflared|tailscale}

Install a tunnel and keep its systemd enablement. Restart it only if running.
Use --preserve-config to install without supplying or changing host settings.
HOST_UPLINK is the host interface used for outbound traffic.
HOST_IPV4 is the local IPv4 address that serves Tailscale traffic.
USAGE
}

preserve_config=0
no_restart=0
if [[ "${1:-}" == --preserve-config ]]; then
	preserve_config=1
	shift
	if [[ "${1:-}" == --no-restart ]]; then
		no_restart=1
		shift
	fi
fi
service="${1:-}"
case "$service" in
cloudflared)
	unit=cloudflared-docker.service
	container=cloudflared
	;;
tailscale)
	unit=tailscaled.service
	container=tailscaled
	;;
-h | --help)
	usage
	exit 0
	;;
*)
	usage >&2
	exit 2
	;;
esac

uplink=""
host_ipv4=""
if ((preserve_config)); then
	[[ $# == 1 ]] || {
		usage >&2
		exit 2
	}
else
	if [[ "$service" == cloudflared ]]; then
		[[ $# == 2 ]] || {
			usage >&2
			exit 2
		}
	else
		[[ $# == 3 && "$3" =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]] || {
			usage >&2
			exit 2
		}
	fi
	uplink="$2"
	host_ipv4="${3:-}"
	[[ "$uplink" =~ ^[[:alnum:]_.:-]+$ ]] || {
		usage >&2
		exit 2
	}
fi

sudo.guard.requireRoot "$0"
for tool in docker nft ip ufw apparmor_parser setfacl; do
	log.requireCommand "$tool" "Install LiteNAS runtime dependencies."
done
docker info >/dev/null
if ((!preserve_config)); then
	ip link show dev "$uplink" >/dev/null
	if [[ "$service" == tailscale ]]; then
		ip -o -4 addr show | awk -v ip="$host_ipv4" '{split($4, a, "/"); if (a[1] == ip) found=1} END {exit !found}'
	fi
fi

libexec=/usr/libexec/lite-nas
source_bundle="$LITE_NAS_REPO_ROOT/configs/optional-containers"
bundle="$libexec/configs/optional-containers"
env_file="/etc/lite-nas/$service-container.env"
# Do not replace native or externally managed units. Existing state and
# credentials can be reused once the old deployment has been retired.
if [[ ! -f "$env_file" ]] && {
	systemctl cat "$unit" >/dev/null 2>&1 ||
		docker container inspect "$container" >/dev/null 2>&1 ||
		{ [[ "$service" == cloudflared ]] && systemctl is-active --quiet cloudflared.service; }
}; then
	if ((preserve_config)); then
		log.warn "Keeping the externally managed $service deployment."
		exit 0
	fi
	log.error "Retire the existing $service deployment before installing its LiteNAS unit."
	exit 1
fi

if ((!preserve_config)) && [[ -f "$env_file" ]] && systemctl is-active --quiet "$unit" &&
	{ ! grep -Fxq "HOST_UPLINK=$uplink" "$env_file" || ! grep -Fxq "HOST_IPV4=$host_ipv4" "$env_file"; }; then
	log.error "Stop $unit before changing its host interface or address."
	exit 1
fi

if [[ "$source_bundle" != "$bundle" ]]; then
	image_tag="$(packageVersion.serviceImageTag)"
	install -d -m 0755 "$bundle"
	cp -R -- "$source_bundle/." "$bundle/"
	deploy.installGeneratedFile "$bundle/image-version" 0644 printf '%s\n' "$image_tag"
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/aide/aide.conf.d/86_litenas_docker_images" \
		"$libexec/configs/etc/aide/aide.conf.d/86_litenas_docker_images"
	deploy.installExecutable "$script_dir/refresh-docker-aide-rules.py" "$libexec/scripts/deploy/refresh-docker-aide-rules.py"
fi

if [[ "$service" == tailscale ]]; then
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/lite-nas-share-network.service" \
		/etc/systemd/system/lite-nas-share-network.service
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/docker-networks/share.nft" \
		/etc/lite-nas/docker-networks/share.nft
	if [[ "$LITE_NAS_REPO_ROOT" != "$libexec" ]]; then
		deploy.installExecutable "$LITE_NAS_REPO_ROOT/scripts/deploy/share-network.sh" "$libexec/scripts/deploy/share-network.sh"
	fi
fi

network_options="/etc/lite-nas/docker-networks/$service.args"
if [[ ! -e "$network_options" ]]; then
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/docker-networks/$service.args" "$network_options"
fi
log.info "Preparing the $service Docker bridge."
"$bundle/network.sh" "$service" prepare
log.info "Docker bridge is ready: $service-docker"

uid=0
gid=0
if [[ "$service" == cloudflared ]]; then
	account=lite-nas-cloudflared
	if ! id "$account" >/dev/null 2>&1; then
		useradd --system --user-group --no-create-home --shell /usr/sbin/nologin "$account"
	fi
	uid="$(id -u "$account")"
	gid="$(id -g "$account")"
else
	install -d -m 0700 /var/lib/tailscale
	install -d -m 0750 /var/cache/lite-nas/tailscale
fi

# Systemd's host launcher writes the mirror log as root.
deploy.containerizedGoService.prepareLogTarget root root /var/log/lite-nas \
	"/var/log/lite-nas/${unit%.service}.log"
deploy.containerizedGoService.installLogAnalysisDropIn \
	"$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/$service.json"
deploy.containerizedGoService.activateLogAnalysisForwarding

profile="$service-docker"
install -D -m 0644 "$bundle/$service/apparmor/$profile" "/etc/apparmor.d/$profile"
apparmor_parser -r "/etc/apparmor.d/$profile"
if ((!preserve_config)) || [[ ! -f "$env_file" ]]; then
	selected_image=""
	if [[ -f "$env_file" ]]; then
		selected_image="$(sed -n 's/^SERVICE_IMAGE=//p' "$env_file")"
	fi
	deploy.installGeneratedFile "$env_file" 0600 \
		printf 'SERVICE_UID=%s\nSERVICE_GID=%s\nHOST_UPLINK=%s\nHOST_IPV4=%s\nSERVICE_IMAGE=%s\n' \
		"$uid" "$gid" "$uplink" "$host_ipv4" "$selected_image"
fi
for asset in "$bundle/$service/systemd/"*; do
	install -m 0644 "$asset" "/etc/systemd/system/${asset##*/}"
done

systemctl daemon-reload
if [[ "$service" == tailscale ]] && systemctl is-active --quiet lite-nas-share-network.service; then
	systemctl reload lite-nas-share-network.service
fi
read -r image_tag <"$bundle/image-version"
selected_image="$(sed -n 's/^SERVICE_IMAGE=//p' "$env_file")"
case "$selected_image" in
"lite-nas/$service:$image_tag" | "lite-nas/$service:$image_tag-updated")
	if docker image inspect "$selected_image" >/dev/null 2>&1; then
		if ((!no_restart)); then systemctl try-restart "$unit"; fi
		exit 0
	fi
	;;
esac
if ((no_restart)); then
	"$bundle/update.sh" "$service" --no-restart
else
	systemctl start "$service-update.service"
fi
