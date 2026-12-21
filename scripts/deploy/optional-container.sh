#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/containerized-go-service.sh"

usage() {
	cat <<'USAGE'
Usage: optional-container.sh [--adopt [--start]] cloudflared HOST_UPLINK
       optional-container.sh [--adopt [--start]] tailscale HOST_UPLINK HOST_IPV4
       optional-container.sh --preserve-config [--no-restart] {cloudflared|tailscale}

Install a tunnel and keep its systemd enablement. Restart it only if running.
Use --adopt from an independent connection to replace a standalone Docker unit.
Add --start after --adopt to start and verify a previously stopped tunnel.
Use --preserve-config to install without supplying or changing host settings.
HOST_UPLINK is the host interface used for outbound traffic.
HOST_IPV4 is the local IPv4 address that serves Tailscale traffic.
USAGE
}

preserve_config=0
no_restart=0
adopt=0
restart_adopted=0
start_adopted=0
if [[ "${1:-}" == --adopt ]]; then
	adopt=1
	shift
	if [[ "${1:-}" == --start ]]; then
		start_adopted=1
		shift
	fi
elif [[ "${1:-}" == --preserve-config ]]; then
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
legacy_unit="/etc/systemd/system/$unit"
legacy_root="/var/lib/$service-docker"
standalone_defaults=/etc/lite-nas/tailscale-standalone.env

# Recognize only the standalone Docker units shipped with the original bridges.
# Read their settings as data. Never execute an old network script as root.
if ((preserve_config && !no_restart)) && [[ "$source_bundle" == "$bundle" &&
	! -e "$env_file" && ! -L "$env_file" && -f "$legacy_unit" ]] &&
	grep -Fq "local/$service-docker:latest" "$legacy_unit" &&
	grep -Fxq "ExecStart=$legacy_root/scripts/network-start.sh" "/etc/systemd/system/$service-network.service"; then
	uplink="$(awk -F '"' -v bridge="br-$service" '/oifname "/ && $2 != bridge {print $2}' \
		"$legacy_root/host/etc/nftables.d/$service-docker.nft" | sort -u)"
	if [[ ! "$uplink" =~ ^[[:alnum:]_.:-]+$ ]] || ! ip link show dev "$uplink" >/dev/null; then
		log.error "Cannot verify standalone $service uplink. Leaving the existing deployment intact."
		exit 1
	fi
	if [[ "$service" == tailscale ]]; then
		host_ipv4="$(sed -n 's/^HOST_IP="\([0-9.]*\)"$/\1/p' "$legacy_root/scripts/network-start.sh")"
		if ! ip -o -4 addr show dev "$uplink" | awk -v ip="$host_ipv4" '{split($4,a,"/"); if (a[1]==ip) found=1} END {exit !found}'; then
			log.error "Cannot verify the standalone Tailscale address on $uplink."
			exit 1
		fi
	fi
	adopt=1
	if systemctl is-enabled --quiet "$unit"; then start_adopted=1; fi
	log.info "Migrating standalone $service on $uplink using the packaged image."
fi

if ((adopt)); then
	identity=/etc/cloudflared/token
	identity_mount=/etc/cloudflared/token
	if [[ "$service" == tailscale ]]; then
		identity=/var/lib/tailscale/tailscaled.state
		identity_mount=/var/lib/tailscale
	fi
	if [[ -e "$env_file" || -L "$env_file" || ! -s "$identity" || -L "$identity" ]] ||
		[[ "$(systemctl show -p FragmentPath --value "$unit")" != "$legacy_unit" ]] ||
		! grep -Fq 'ExecStart=/usr/bin/docker run ' "$legacy_unit" ||
		! grep -Fq -- "--name=$container " "$legacy_unit" ||
		! grep -Fq "source=$identity_mount,target=$identity_mount" "$legacy_unit" ||
		! grep -Fxq "ExecStart=/var/lib/$service-docker/scripts/network-start.sh" "/etc/systemd/system/$service-network.service" ||
		systemctl is-active --quiet "$service-update.service" ||
		{ [[ "$service" == cloudflared ]] && systemctl is-active --quiet cloudflared.service; }; then
		log.error "Expected a standalone $service Docker deployment with its existing identity and no competing service or update."
		exit 1
	fi
elif [[ ! -f "$env_file" ]] && {
	systemctl cat "$unit" >/dev/null 2>&1 ||
		docker container inspect "$container" >/dev/null 2>&1 ||
		{ [[ "$service" == cloudflared ]] && systemctl is-active --quiet cloudflared.service; }
}; then
	if ((preserve_config)); then
		log.warn "Keeping the externally managed $service deployment. Use optional-container.sh --adopt for standalone Docker migration."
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

archive=""
if [[ "$source_bundle" == "$bundle" ]]; then
	archive="$libexec/$service-image.tar"
	if [[ ! -s "$archive" ]]; then
		log.error "Missing packaged tunnel image: $archive"
		exit 1
	fi
else
	image_tag="$(packageVersion.serviceImageTag)"
	install -d -m 0755 "$bundle"
	cp -R -- "$source_bundle/." "$bundle/"
	deploy.installGeneratedFile "$bundle/image-version" 0644 printf '%s\n' "$image_tag"
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/aide/aide.conf.d/86_litenas_docker_images" \
		"$libexec/configs/etc/aide/aide.conf.d/86_litenas_docker_images"
	deploy.installExecutable "$script_dir/refresh-docker-aide-rules.py" "$libexec/scripts/deploy/refresh-docker-aide-rules.py"
fi

if ((adopt)); then
	if [[ "$service" == tailscale ]]; then
		if [[ -e "$standalone_defaults" || -L "$standalone_defaults" ]]; then
			log.error "Refusing to overwrite $standalone_defaults"
			exit 1
		fi
		# The published UDP port and both firewall policies must agree.
		if ! grep -Eq "^PORT=(41641|\"41641\"|'41641')[[:space:]]*$" /etc/default/tailscaled ||
			[[ "$(grep -c '^PORT=' /etc/default/tailscaled)" != 1 ]]; then
			log.error "Expected PORT=41641 in /etc/default/tailscaled. Leaving the standalone deployment intact."
			exit 1
		fi
	fi
	[[ -d /var/backups ]] || install -d /var/backups
	backup="$(mktemp -d "/var/backups/lite-nas-$service.XXXXXX")"
	log.info "Saving standalone $service files in $backup"
	for asset in "$bundle/$service/systemd/"*; do
		cp -a --parents "/etc/systemd/system/${asset##*/}" "$backup"
	done
	profile_path="/etc/apparmor.d/$service-docker"
	if [[ -f "$profile_path" && ! -L "$profile_path" ]]; then
		cp -a --parents "$profile_path" "$backup"
	else
		# Standalone installations can have a loaded profile only in the project tree.
		legacy_profile="$legacy_root/apparmor/$service-docker"
		[[ -f "$legacy_profile" && ! -L "$legacy_profile" && ! -L "$profile_path" ]] || {
			log.error "Missing standalone AppArmor profile for $service."
			exit 1
		}
		apparmor_parser -Q -T "$legacy_profile"
		install -D -m 0644 "$legacy_profile" "$backup$profile_path"
	fi
	for file in /etc/systemd/system/"$service"*".d" /etc/lite-nas/docker-networks/"$service.args" \
		/etc/lite-nas/log-analysis/rules.d/"$service.json" /etc/rsyslog.d/30-lite-nas-log-analysis.conf \
		/etc/apparmor.d/rsyslog.d/lite-nas-log-analysis; do
		if [[ -e "$file" || -L "$file" ]]; then cp -a --parents "$file" "$backup"; fi
	done
	if [[ "$service" == tailscale ]]; then
		for file in /etc/default/tailscaled /etc/systemd/system/lite-nas-share-network.service /etc/lite-nas/docker-networks/share.nft; do
			if [[ -e "$file" || -L "$file" ]]; then cp -a --parents "$file" "$backup"; fi
		done
	fi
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

# Restore the standalone files if the cutover or readiness check fails.
restore_standalone() {
	local status=$? asset
	trap - EXIT
	if ((status == 0)); then return; fi
	log.error "Restoring $service from $backup after failed migration."
	systemctl stop "$unit" "$service-network.service"
	if [[ -f "$backup/identity" ]]; then cp -a "$backup/identity" "$identity"; fi
	for asset in "$backup/etc/systemd/system/"*; do
		cp -a "$asset" /etc/systemd/system/
	done
	cp -a "$backup/etc/apparmor.d/$profile" /etc/apparmor.d/
	apparmor_parser -r "/etc/apparmor.d/$profile"
	if [[ "$service" == tailscale && -L "$standalone_defaults" ]]; then
		mv "$standalone_defaults" "$backup/"
	fi
	if [[ -f "$env_file" ]]; then mv "$env_file" "$backup/"; fi
	systemctl daemon-reload
	if ((restart_adopted)); then systemctl start "$unit"; fi
	exit "$status"
}

retire_legacy_cloudflared_container() {
	local old_container image state mounts
	local -a legacy_containers=()
	mapfile -t legacy_containers < <(
		docker container ls --all --filter 'name=cloudflared-legacy-' --format '{{.Names}}'
	)
	for old_container in "${legacy_containers[@]}"; do
		image="$(docker container inspect --format '{{.Config.Image}}' "$old_container")"
		state="$(docker container inspect --format '{{.State.Status}}' "$old_container")"
		mounts="$(docker container inspect --format \
			'{{range .Mounts}}{{printf "%s|%s|%s|%t\n" .Type .Source .Destination .RW}}{{end}}' "$old_container")"
		if [[ "$image" != cloudflare/cloudflared:latest ||
			"$mounts" != 'bind|/etc/cloudflared/token|/etc/cloudflared/token|false' ]]; then
			log.warn "Keeping unverified legacy Cloudflared container $old_container."
			continue
		fi
		case "$state" in
		exited | created | dead) ;;
		*)
			log.warn "Keeping Cloudflared container $old_container in state $state."
			continue
			;;
		esac
		docker container rm "$old_container" || return 1
	done
	if [[ -z "$(docker container ls --all --quiet --filter 'ancestor=cloudflare/cloudflared:latest')" ]] &&
		docker image inspect cloudflare/cloudflared:latest >/dev/null 2>&1; then
		if ! docker image rm cloudflare/cloudflared:latest >/dev/null; then
			log.warn "Could not remove the unused cloudflare/cloudflared:latest image."
		fi
	fi
}

profile="$service-docker"
read -r image_tag <"$bundle/image-version"
if ((adopt)); then
	LITE_NAS_TUNNEL_ARCHIVE="$archive" "$bundle/update.sh" "$service" --stage-adoption
	if systemctl is-active --quiet "$unit"; then
		restart_adopted=1
		if [[ "$service" == tailscale ]]; then
			old_ip="$(timeout 5s docker exec tailscaled tailscale ip -4)"
			[[ -n "$old_ip" ]]
		fi
	fi
	trap restore_standalone EXIT
	systemctl stop "$unit" "$service-network.service"
	if docker container inspect "$container" >/dev/null 2>&1; then
		log.error "Container $container still exists after stopping $unit. Check its owner."
		exit 1
	fi
	cp -a "$identity" "$backup/identity.tmp"
	mv "$backup/identity.tmp" "$backup/identity"
	if [[ "$service" == tailscale ]]; then
		ln -s /etc/default/tailscaled "$standalone_defaults"
	fi
fi
install -D -m 0644 "$bundle/$service/apparmor/$profile" "/etc/apparmor.d/$profile"
apparmor_parser -r "/etc/apparmor.d/$profile"
if ((!preserve_config)) || [[ ! -f "$env_file" ]]; then
	selected_image=""
	if ((adopt)); then
		selected_image="lite-nas/$service:$image_tag"
	elif [[ -f "$env_file" ]]; then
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
if ((adopt)); then
	if ((restart_adopted || start_adopted)); then
		systemctl start "$unit"
		if [[ "$service" == cloudflared ]]; then
			"$bundle/cloudflared/wait-online.sh"
		else
			timeout 60s docker exec tailscaled tailscale wait
			new_ip="$(timeout 5s docker exec tailscaled tailscale ip -4)"
			[[ -n "$new_ip" ]]
			if ((restart_adopted)); then [[ "$new_ip" == "$old_ip" ]]; fi
		fi
		expected_id="$(docker image inspect --format '{{.Id}}' "$selected_image")"
		running_id="$(docker container inspect --format '{{.Image}}' "$container")"
		[[ -n "$expected_id" && "$expected_id" == "$running_id" ]]
		if [[ "$service" == cloudflared ]]; then
			retire_legacy_cloudflared_container
		fi
		if [[ -d "$legacy_root" ]]; then
			mv -- "$legacy_root" "$backup/legacy-source"
			log.info "Moved the retired $service source tree to $backup/legacy-source."
		fi
	fi
	trap - EXIT
	exit 0
fi
selected_image="$(sed -n 's/^SERVICE_IMAGE=//p' "$env_file")"
case "$selected_image" in
"lite-nas/$service:$image_tag" | "lite-nas/$service:$image_tag-updated")
	if [[ -z "$archive" ]] && docker image inspect "$selected_image" >/dev/null 2>&1; then
		if ((!no_restart)); then systemctl try-restart "$unit"; fi
		exit 0
	fi
	;;
esac
if ((no_restart)); then
	LITE_NAS_TUNNEL_ARCHIVE="$archive" "$bundle/update.sh" "$service" --no-restart
elif [[ -n "$archive" ]]; then
	LITE_NAS_TUNNEL_ARCHIVE="$archive" "$bundle/update.sh" "$service"
else
	systemctl start "$service-update.service"
fi
