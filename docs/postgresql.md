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
| `4gb` | 64 MiB | 64 MiB | 65 MiB |
| `8gb` | 128 MiB | 128 MiB | 129 MiB |
| `16gb` | 256 MiB | 256 MiB | 257 MiB |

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
   leaves the data and configuration datasets in place and automatically
   creates and enables the private PostgreSQL bridge.
4. Run `sudo systemctl enable --now postgresql-docker.service`. Check
   `journalctl -u postgresql-docker.service -b` and connect from an
   authorized client. Verify `SHOW data_directory`, `SHOW config_file`,
   and an application read before reopening traffic. Inspect the host
   kernel journal for AppArmor denials.

## Private Docker clients

The `lite-nas-postgresql` network gives independently managed Docker
clients a path to the host PostgreSQL listener at **`172.30.85.1:5432`**. Its
internal bridge, `br-ln-pg`, uses `172.30.85.0/28` with inter-container
communication disabled. The host firewall allows only database connections from
that bridge to its gateway. PostgreSQL authentication and database privileges
still apply. [Docker internal network behavior](https://docs.docker.com/reference/cli/docker/network/create/#internal)

1. Check that `172.30.85.0/28` does not overlap a LAN, VPN or Docker network.
   LiteNAS creates this bridge automatically when PostgreSQL is installed or
   upgraded through LiteNAS. For an independently managed PostgreSQL service,
   enable only the bridge using this checkout's script or the packaged script
   under `/usr/libexec/lite-nas`.

   ```bash
   sudo scripts/deploy/postgresql-container.sh --network-only
   ```

2. Check the effective `config_file`, `hba_file`, `listen_addresses` and `port`
   on the running PostgreSQL server. Back up the files. Set
   `listen_addresses = 'localhost,172.30.85.1'` for a deployment that only needs
   localhost and the private bridge. Retain any listener addresses still used
   by separately authorized clients during cutover. A listener change requires
   a PostgreSQL restart. [PostgreSQL listener settings](https://www.postgresql.org/docs/18/runtime-config-connection.html)

3. Keep the existing localhost HBA rules. Add a rule for each required database
   and role from `172.30.85.0/28` at the correct first-match position. For
   example, where the installation already uses TLS and SCRAM:

   ```text
   hostssl app_database app_role 172.30.85.0/28 scram-sha-256
   ```

   Use the deployment's existing TLS and authentication policy.
   [PostgreSQL HBA matching](https://www.postgresql.org/docs/18/auth-pg-hba-conf.html)

4. Restart the existing unit with
   `sudo systemctl --no-pager restart postgresql-docker.service`.
   Attach each authorized client to `lite-nas-postgresql` in its persistent
   deployment configuration. For Compose, declare the network as external and
   add it alongside the client's existing networks. Update its database host
   to `172.30.85.1`, retaining its database name, role and credentials. If TLS
   verifies the server name, use a certificate-matching DNS name that resolves
   to that IP or an IP SAN that matches it.

5. Confirm an authenticated application query and a localhost connection.
   Verify that clients on `docker0` and `br-cloudflared` cannot reach the new
   listener. After cutover, retire the application's old exact firewall
   exceptions, firewall helpers and obsolete HBA entries. Keep rules and
   listeners still used by other authorized clients.

Authorization follows Docker network membership, so an authorized job may use
any IP Docker assigns on this network. Limit Docker control and the ability
to attach containers to trusted operators. Reusing an IP on `docker0` grants
no access to this bridge. Reload the managed rules with
`sudo systemctl --no-pager reload lite-nas-postgresql-network.service`.
To retire the network, detach clients, remove the bridge address from
PostgreSQL's listeners and restart PostgreSQL, disable and stop the network
unit, then remove the Docker network and its two exact UFW rules tagged
`LiteNAS private PostgreSQL` and `LiteNAS PostgreSQL bridge host isolation`.
Remove the dedicated `lite_nas_postgresql` tables in nftables' `inet` and
`bridge` families if they are still loaded. An enrolled PostgreSQL installation will
recreate the bridge on its next LiteNAS upgrade.

### Handoff for a deployment agent

> Inspect the running PostgreSQL unit and the application's persistent
> deployment configuration. Produce one copy-and-paste Bash command for the
> operator to migrate the application to `lite-nas-postgresql` at
> `172.30.85.1:5432`. Verify that the bridge exists. For an independently
> managed PostgreSQL service, use the LiteNAS installer in `--network-only` mode. Discover the effective PostgreSQL configuration
> and HBA paths and back up those files and the app configuration. Add
> localhost and the gateway to the listener as needed and preserve any
> other required listeners during cutover. Add only the app's existing
> database and role to the new subnet HBA policy, preserving authentication
> and TLS. Restart the same PostgreSQL service and verify both listeners.
> Persist the external bridge attachment and update the database host while
> keeping the app's other networks and settings. Redeploy that app and run an
> authenticated read before retiring its exact legacy rules. Verify that
> unapproved networks cannot reach the new listener. Make the command
> rerunnable and restore backed-up configs if cutover checks fail. Keep
> credentials out of output. Leave the PostgreSQL image and data in place.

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
