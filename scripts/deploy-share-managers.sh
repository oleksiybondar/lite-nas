#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/containerized-go-service.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/infrastructure-containers.sh"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/deploy/share-managers.sh"

usage() {
	cat <<'MSG'
Usage: scripts/deploy-share-managers.sh [--init-sharing | [--samba-root PATH] [--nfs-root PATH]] [options]

Options:
  --init-sharing              Initialize empty loopback-only shares on a fresh host.
  --samba-root PATH           Override the saved CIFS host directory.
  --nfs-root PATH             Override the saved NFS host directory.
  --build                     Build manager binaries before installing.
  --image-archives PATH       Load samba-image.tar and nfs-image.tar from PATH.
  --artifacts PATH            Use a build-all output directory.
  --nats-authorization PATH   Install a reviewed authorization fragment for the current NATS configuration.
  --update-gateway            Deploy Web Gateway and the admin panel from --artifacts.
  --no-start                  Install files and images without restarting services.
  -h, --help                  Show this help.
MSG
}

args.parse "$@"
if ! args.assertKnown init-sharing build image-archives samba-root nfs-root artifacts nats-authorization update-gateway no-start h help; then
	usage >&2
	exit 64
fi
if args.has h || args.has help; then
	usage
	exit 0
fi
sudo.guard.requireRoot "scripts/deploy-share-managers.sh"
deploy.containerizedGoService.requireTools

initialize=0
samba_root=""
nfs_root=""
if args.has init-sharing; then
	if args.has samba-root || args.has nfs-root; then
		log.error "--init-sharing uses its own empty data directories."
		exit 64
	fi
	initialize=1
	samba_root=/srv/lite-nas/shares/samba
	nfs_root=/srv/lite-nas/shares/nfs
	deploy.sharing.checkInitialization
else
	if args.has samba-root; then
		samba_root="$(args.require_arg samba-root)"
	else
		samba_root="$(deploy.sharing.savedRoot samba)"
	fi
	if args.has nfs-root; then
		nfs_root="$(args.require_arg nfs-root)"
	else
		nfs_root="$(deploy.sharing.savedRoot nfs)"
	fi
	if [ -z "$samba_root" ] || [ -z "$nfs_root" ]; then
		log.error "No saved share root for one or both protocols. Provide the missing --samba-root or --nfs-root."
		exit 64
	fi
fi

# Only explicitly approved, canonical host directories become writable data mounts.
for root in "$samba_root" "$nfs_root"; do
	if [[ ! "$root" =~ ^/[A-Za-z0-9._/-]+$ || "$(realpath -m -- "$root")" != "$root" ]] ||
		{ [ "$initialize" = 0 ] && [ ! -d "$root" ]; }; then
		log.error "Share root must be a canonical absolute directory: $root"
		exit 1
	fi
done

should_start=1
if args.has no-start; then should_start=0; fi
if [ "$should_start" = 1 ]; then
	for native_unit in smbd.service nmbd.service samba-ad-dc.service nfs-kernel-server.service nfs-server.service; do
		if systemctl is-active --quiet "$native_unit"; then
			log.error "Native share unit is active: $native_unit. Stage with --no-start and stop it during cutover."
			exit 1
		fi
	done
	if [ "$initialize" = 0 ]; then
		for config in /etc/samba/smb.conf /etc/ganesha/ganesha.conf; do
			if [ ! -f "$config" ]; then
				log.error "Configure the daemon before cutover: $config"
				exit 1
			fi
		done
		if [ ! -d /var/lib/samba ]; then
			log.error "Prepare the Samba state directory before cutover: /var/lib/samba"
			exit 1
		fi
	fi
fi
if [ "$(docker info --format '{{.CgroupDriver}} {{.CgroupVersion}}')" != 'systemd 2' ]; then
	log.error "The sharing slices require Docker's systemd cgroup driver and cgroup v2."
	exit 1
fi

artifacts=""
binaries=""
archive_dir=""
build_dir=""
nats_validation_dir=""
trap 'if [ -n "$build_dir" ]; then rm -rf -- "$build_dir"; fi; if [ -n "$nats_validation_dir" ]; then rm -rf -- "$nats_validation_dir"; fi' EXIT
if args.has artifacts; then
	artifacts="$(realpath -- "$(args.require_arg artifacts)")"
	binaries="$artifacts/share-managers"
fi
if args.has image-archives; then
	archive_dir="$(realpath -- "$(args.require_arg image-archives)")"
elif args.has build; then
	build_dir="$(mktemp -d)"
	binaries="$build_dir"
	"$SCRIPT_DIR/build-share-managers.sh" --output-dir="$binaries"
elif [ -z "$binaries" ]; then
	binaries="$LITE_NAS_REPO_ROOT/.build/share-managers/linux-$(build.resolveTargetArch)"
fi
if args.has update-gateway; then
	if [ -z "${artifacts:-}" ] || [ ! -x "$artifacts/web-gateway" ] || [ ! -f "$artifacts/admin-panel/index.html" ]; then
		log.error "--update-gateway requires a build-all directory supplied with --artifacts."
		exit 1
	fi
fi
if [ -n "$archive_dir" ]; then
	for archive in samba-image.tar nfs-image.tar; do
		if [ ! -f "$archive_dir/$archive" ]; then
			log.error "Missing sharing image archive: $archive_dir/$archive"
			exit 1
		fi
	done
	share_sources="$archive_dir/share-sources"
else
	share_sources="$binaries/share-sources"
	for binary in share-container samba-manager nfs-manager; do
		if [ ! -x "$binaries/$binary" ]; then
			log.error "Missing build artifact $binaries/$binary. Pass --build or run build-share-managers.sh."
			exit 1
		fi
	done
fi

if [ ! -x "$share_sources" ]; then
	log.error "Missing host directory attachment broker: $share_sources"
	exit 1
fi

authorization=/etc/nats-server/authorization.conf
if args.has nats-authorization; then
	authorization="$(realpath -- "$(args.require_arg nats-authorization)")"
fi
if [ ! -f "$authorization" ]; then
	log.error "NATS authorization configuration was not found: $authorization"
	exit 1
fi
nats_group="$(id -gn nats)"
nats_validation_dir="$(mktemp -d)"
chown "root:$nats_group" "$nats_validation_dir"
chmod 0750 "$nats_validation_dir"
staged_authorization="$nats_validation_dir/authorization.conf"
install -o root -g "$nats_group" -m 0640 -- "$authorization" "$staged_authorization"
if ! args.has nats-authorization; then
	deploy.sharing.addSambaPasswordAuthorization "$staged_authorization"
fi
for subject in samba-manager.rpc.list samba-manager.rpc.share.create samba-manager.rpc.user.enroll samba-manager.rpc.user.password nfs-manager.rpc.list nfs-manager.rpc.export.create; do
	if [ "$(grep -Fc "\"$subject\"" "$staged_authorization" || true)" -lt 2 ]; then
		log.error "NATS must authorize the manager subscription and Web Gateway publication for $subject. Supply an updated file with --nats-authorization."
		exit 1
	fi
done
"$SCRIPT_DIR/rotate-nats-certificates.sh" --if-missing --no-restart --user lite-nas-samba-manager --user lite-nas-nfs-manager
"$SCRIPT_DIR/rotate-auth-token-certificates.sh" --if-missing
deploy.infrastructure.validateNatsConfig "$(id -u nats):$(id -g nats)" "$nats_validation_dir/authorization.conf"
if ! cmp -s -- "$nats_validation_dir/authorization.conf" /etc/nats-server/authorization.conf; then
	cp -p -- /etc/nats-server/authorization.conf "/etc/nats-server/authorization.conf.$(date -u +%Y%m%dT%H%M%SZ).backup"
	install -o root -g "$nats_group" -m 0640 -- "$nats_validation_dir/authorization.conf" /etc/nats-server/authorization.conf
fi

if [ "$initialize" = 1 ]; then deploy.sharing.initialize; fi

deploy.installExecutable "$share_sources" /usr/libexec/lite-nas/share-sources
for helper in share-network.sh share-listeners.sh; do
	if [ "$LITE_NAS_REPO_ROOT" != /usr/libexec/lite-nas ]; then
		install -D -m 0755 "$LITE_NAS_REPO_ROOT/scripts/deploy/$helper" "/usr/libexec/lite-nas/scripts/deploy/$helper"
	fi
done
install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/docker-networks/share.nft" /etc/lite-nas/docker-networks/share.nft
for template in lite-nas-share-sources@.service lite-nas-share-network.service; do
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/$template" "/etc/systemd/system/$template"
done

for protocol in samba nfs; do
	manager="$protocol-manager"
	account="lite-nas-$manager"
	image="lite-nas/$protocol:$(packageVersion.serviceImageTag)"
	unit="lite-nas-$protocol.service"
	slice="system-lite-nas-$protocol.slice"
	profile="usr.libexec.lite-nas.$protocol-container"
	root="$samba_root"
	if [ "$protocol" = nfs ]; then root="$nfs_root"; fi
	if ! id "$account" >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid "$account" "$account"
	fi
	if [ "$(id -gn "$account")" != "$account" ]; then
		log.error "Expected a dedicated primary group for $account."
		exit 1
	fi
	setfacl -m "g:$account:r" /etc/lite-nas/certificates/auth/token-signing.crt
	deploy.installMergedConfig "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/$manager.conf" "/etc/lite-nas/$manager.conf" root "$account"
	deploy.containerizedGoService.setConfigValue "/etc/lite-nas/$manager.conf" messaging url \
		tls://lite-nas-nats-operational:4222 tls://127.0.0.1:4222
	sed -i '\|^unix_socket=/run/lite-nas-nats/broker.sock$|d' "/etc/lite-nas/$manager.conf"
	deploy.containerizedGoService.setConfigValue "/etc/lite-nas/$manager.conf" sharing roots /shares ""
	deploy.containerizedGoService.setConfigValue "/etc/lite-nas/$manager.conf" logging file_path "/var/log/$manager.log" "/var/log/lite-nas/$manager.log"
	deploy.containerizedGoService.prepareLogTarget "$account" "$account" /var/log/lite-nas "/var/log/lite-nas/$manager.log"
	if [ -n "$archive_dir" ]; then
		deploy.containerizedGoService.installImage "" "$image" "" "$manager" "$archive_dir/$protocol-image.tar"
	else
		deploy.containerizedGoService.installImage "$binaries/$manager" "$image" "$LITE_NAS_REPO_ROOT/docker/$protocol/Dockerfile" "$manager" "" "$binaries/share-container" share-container
	fi
	if [ "$protocol" = samba ]; then
		if [ "$initialize" = 1 ]; then deploy.sharing.prepareSambaState; fi
		deploy.sharing.configureSambaGuests
		deploy.sharing.repairSambaEnrollment "$image"
	fi
	deploy.containerizedGoService.installEnvironment "$account" "$account" "/etc/lite-nas/$manager.env" SHARE_MANAGER "$image"
	printf 'SHARE_ROOT=%s\n' "$root" >>"/etc/lite-nas/$manager.env"
	deploy.containerizedGoService.installProfile "$profile"
	deploy.containerizedGoService.installLogAnalysisDropIn "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/log-analysis/rules.d/$manager.json"
	install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/lite-nas/backup.d/$manager.conf" "/etc/lite-nas/backup.d/$manager.conf"
	for systemd_file in "$unit" "lite-nas-$manager.service" "$slice"; do
		install -D -m 0644 "$LITE_NAS_REPO_ROOT/configs/etc/systemd/system/$systemd_file" "/etc/systemd/system/$systemd_file"
	done
	install -d -m 0755 "/etc/systemd/system/$unit.d"
	printf '[Unit]\nRequiresMountsFor=%s\n' "$root" >"$nats_validation_dir/$unit-share-root.conf"
	install -m 0644 -- "$nats_validation_dir/$unit-share-root.conf" "/etc/systemd/system/$unit.d/share-root.conf"
done

install -d -m 0750 -o lite-nas-nfs-manager -g lite-nas-nfs-manager /var/lib/lite-nas/nfs
if [ ! -e /var/lib/lite-nas/nfs/exports.conf ]; then
	install -m 0600 -o lite-nas-nfs-manager -g lite-nas-nfs-manager /dev/null /var/lib/lite-nas/nfs/exports.conf
fi
install -d -m 0700 /var/lib/lite-nas/nfs-recovery
systemctl daemon-reload
if systemctl is-active --quiet lite-nas-share-network.service; then
	systemctl reload lite-nas-share-network.service
fi

if [ "$should_start" = 1 ]; then
	deploy.containerizedGoService.activateLogAnalysisForwarding
	deploy.infrastructure.refreshNatsAuthorization
fi
if args.has update-gateway; then
	gateway_options=()
	if [ "$should_start" = 0 ]; then gateway_options+=(--no-start); fi
	"$SCRIPT_DIR/deploy-web-gateway.sh" --skip-bootstrap --binary "$artifacts/web-gateway" --assets-source "$artifacts/admin-panel" "${gateway_options[@]}"
fi
if [ "$should_start" = 1 ]; then
	systemctl try-restart lite-nas-share-sources@samba.service lite-nas-share-sources@nfs.service
	deploy.enableAndRefreshService lite-nas-samba.service
	deploy.enableAndRefreshService lite-nas-nfs.service
fi
