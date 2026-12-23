# Optional PostgreSQL 18 container

LiteNAS builds the latest PostgreSQL 18 minor release available from the
signed PostgreSQL APT repository on the Ubuntu 26.04 LiteNAS base. The
build requires 18.7 or later within major version 18. An existing PostgreSQL
18 cluster can use a newer PostgreSQL 18 minor release in place. PostgreSQL 19
requires a major-version migration before it can use that data.

The LiteNAS Debian package ships the image as `lite-nas/postgresql:<release-tag>`
and includes the systemd resource slice. First activation is opt-in. The
installer loads the local image archive, and running containers use that
release tag with pulling disabled. LiteNAS package upgrades refresh an enrolled
installation and restart it if it was running. They leave stopped installations
stopped. Source deployments build the same image locally as part of deployment.

| Host path | Container path | Access |
| --- | --- | --- |
| `/var/lib/postgresql-docker` | `/var/lib/postgresql` | Read/write |
| `/etc/postgresql-docker` | `/etc/postgresql-custom` | Read-only |
| Host-side log mirror `/var/log/lite-nas/postgresql-docker.log` | Standard output and error | Host launcher appends |

The data and configuration mountpoints are expected to be backed by
`LiteNAS/postgresql/lib` and `LiteNAS/postgresql/etc`. Keep their mount
definitions in the host's ZFS or systemd configuration. The unit orders itself
after ZFS mounting, Docker, LiteNAS startup preparation, AppArmor, and
network-online. Both PostgreSQL paths must be mountpoints. For systemd-managed
mounts, `RequiresMountsFor=` also pulls in and orders the corresponding units.

The service runs as `postgres` with UID and GID 999, matching the existing
cluster. The host user namespace preserves bind-mount ownership. Host
networking preserves the meaning of `listen_addresses` and existing client
addresses in `pg_hba.conf`. A Docker client that connects to the host needs
a host address bound by PostgreSQL, a matching `pg_hba.conf` entry for its
source network, and host firewall permission. Host networking alone does
not grant access from a Docker bridge. The Cloudflare and Tailscale
bridges do not publish PostgreSQL. The image has a read-only root filesystem.
Docker drops all capabilities, disables privilege escalation, and applies
the `postgresql-docker` AppArmor profile. The only writable mount outside
the data directory is private runtime storage. PostgreSQL logs to stderr
with its file collector disabled. The host mirrors output to the journal
and LiteNAS Log Analysis, which matches client authentication rejections.
The PostgreSQL container RAM cap and its systemd slice limits scale with the
selected LiteNAS performance profile.

| Profile | Container RAM | Slice `MemoryHigh` | Slice `MemoryMax` |
| --- | ---: | ---: | ---: |
| `4gb` | 128 MiB | 128 MiB | 129 MiB |
| `8gb` | 256 MiB | 256 MiB | 257 MiB |
| `16gb` | 512 MiB | 512 MiB | 513 MiB |

Docker's combined RAM and swap limit equals its RAM cap in every profile.
Systemd also disables swap for the slice and the service launcher, which
runs outside the container slice.

## Adopt an existing cluster

1. While the old service is running, record its effective `data_directory`,
   configuration and HBA paths, extensions, and the PostgreSQL minor version.
   The image supplies `PGDATA=/var/lib/postgresql/18/docker`; a configured
   `data_directory` still takes precedence. Check that the config, included
   files, TLS material, WAL, and any tablespaces resolve under the bind mounts.
   If third-party extensions or locale-dependent indexes are in use, test the
   Ubuntu build against a restored copy first. The image change can change
   libc or ICU collation versions. Review any collation warnings before
   bringing clients back.
2. Take the backup below. Save the original unit and profile for rollback.
   Stop the old service and verify the cluster shut down cleanly.
3. On a packaged host run
   `sudo /usr/libexec/lite-nas/scripts/deploy/postgresql-container.sh`.
   From a checkout run `sudo scripts/deploy/postgresql-container.sh` after
   applying the current LiteNAS configuration. The installer refuses an
   active unit or an existing container. It uses the host's `postgres`
   account at 999:999 or creates it if those IDs are free. Resolve any
   existing account or group collision before running it. The installer
   leaves the data and configuration datasets in place.
4. Run `sudo systemctl enable --now postgresql-docker.service`. Check
   `journalctl -u postgresql-docker.service -b` and connect from an
   authorized client. Verify `SHOW data_directory`, `SHOW config_file`,
   and an application read before reopening traffic. Inspect the host
   kernel journal for AppArmor denials.

## Private Docker clients

Keep PostgreSQL on the host network so existing clients can continue to
use a host address. Use a dedicated Docker network for the containers that
need database access. Keep the Cloudflare and Tailscale bridges separate
from that network.

1. Inspect the client container's network attachments with
   `docker inspect --format '{{json .NetworkSettings.Networks}}' CONTAINER`.
   Inspect the selected network's subnet and gateway with
   `docker network inspect --format '{{json .IPAM.Config}}' NETWORK`.
   If the app needs a new network, pick a subnet that does not overlap the
   LAN or existing Docker networks and create it with
   `docker network create --driver bridge --subnet SUBNET NETWORK`.
   Add only the database clients to it through their Compose or container
   configuration.
2. Select a host address reachable from the client network. Make sure
   `listen_addresses` includes it, while preserving any addresses used by
   existing clients. Point the application at that address or a hostname
   that resolves to it from the container.
3. Allow the client subnet in `pg_hba.conf` for the required databases and
   roles using the cluster's authentication policy. Scope the host firewall
   allowance to the client bridge, source subnet, destination address, and
   PostgreSQL port.
4. Verify an authenticated connection from the actual application container.
   Check its application user and database. Verify that only authorized
   networks can reach the listener before treating the path as ready.

## Back up the cluster and configuration

Use a matched pair of ZFS snapshots. A LiteNAS `postgresql-container`
backup captures the runtime environment, AppArmor policy and Log Analysis
rules. The ZFS pair captures cluster data and PostgreSQL settings. Run the
following as root in Bash with an existing private, off-pool backup
destination. Quiesce clients and configuration changes before stopping the
service. This recipe assumes WAL and tablespaces are inside the two
datasets and there are no child datasets. Include any provisioned child or
external datasets in the same backup before resuming the service.

```bash
set -euo pipefail
umask 077
backup_root=/path/to/off-pool-backups
stamp="postgresql-$(date -u +%Y%m%dT%H%M%SZ)"
mkdir "$backup_root/$stamp"
cd "$backup_root/$stamp"

systemctl stop postgresql-docker.service
# Confirm clean shutdown in the journal before taking the snapshots.
zfs snapshot "LiteNAS/postgresql/lib@$stamp" "LiteNAS/postgresql/etc@$stamp"
systemctl start postgresql-docker.service

zfs send "LiteNAS/postgresql/lib@$stamp" >lib.zfs
zfs send "LiteNAS/postgresql/etc@$stamp" >etc.zfs
sha256sum lib.zfs etc.zfs >SHA256SUMS
```

If the snapshot step fails, bring the unchanged production service back up
after checking the error. Retain the snapshot pair until both streams are
verified and have been tested by receiving them on a recovery host. The
streams can contain credentials and database contents, so use encrypted
backup storage with restricted access.

## Restore the cluster

1. Verify the pair using `sha256sum -c SHA256SUMS`. Receive both streams on
   the same ZFS host or a recovery host using fresh dataset names and
   mountpoints. This example keeps the received copies separate from live
   storage.

   ```bash
   set -euo pipefail
   zfs create -o mountpoint=none LiteNAS/postgresql-recovery
   zfs receive -u -o mountpoint=/mnt/postgresql-recovery/lib \
       LiteNAS/postgresql-recovery/lib <lib.zfs
   zfs receive -u -o mountpoint=/mnt/postgresql-recovery/etc \
       LiteNAS/postgresql-recovery/etc <etc.zfs
   zfs mount LiteNAS/postgresql-recovery/lib
   zfs mount LiteNAS/postgresql-recovery/etc
   ```

2. Check that the received configuration points to the recovered PostgreSQL
   18 cluster. For an in-place restore, stop PostgreSQL, confirm the live
   datasets are mounted at their intended paths, and take a fresh rollback
   snapshot of both live datasets. With clients disconnected, preview
   each copy with `--dry-run --itemize-changes`, then apply the pair as root.
   `--delete` removes files absent from the backup, including newer WAL. Only
   run these commands against the confirmed live restore destinations.

   ```bash
   set -euo pipefail
   mountpoint -q /mnt/postgresql-recovery/lib
   mountpoint -q /mnt/postgresql-recovery/etc
   mountpoint -q /var/lib/postgresql-docker
   mountpoint -q /etc/postgresql-docker
   rsync -aHAXx --numeric-ids --delete /mnt/postgresql-recovery/lib/ /var/lib/postgresql-docker/
   rsync -aHAXx --numeric-ids --delete /mnt/postgresql-recovery/etc/ /etc/postgresql-docker/
   ```

3. Use a compatible PostgreSQL 18 image with the cluster's extensions.
   If restoring LiteNAS runtime metadata on another host, run the installer
   after restoring it so the environment points to the local image and
   account. Reload any restored or customized AppArmor policy before the
   start. Start the unit, check recovery in the logs, and verify a connection
   and application read before allowing client writes. Keep the rollback
   snapshots and the received datasets until validation is complete.
