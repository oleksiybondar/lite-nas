# CIFS and NFS managers

The admin panel exposes **Sharing → CIFS** and **Sharing → NFS**.
Both views use the authenticated Web Gateway API under /api/sharing.
Signed-in users can see public SMB shares, their assigned SMB shares, and
their own enrolled SMB account. Users can change their own SMB password.
Administrators see all managed SMB accounts and can reset an enrolled
account's password. The gateway and manager both check account ownership.
Enrollment, share creation, and NFS management require an administrator.

## Initialize a fresh host

On a host with LiteNAS and its Sharing UI already installed, run:

```bash
./scripts/build-share-managers.sh && sudo ./scripts/deploy-share-managers.sh --init-sharing
```

For a full source deployment use `sudo ./scripts/deploy-all.sh --init-sharing`.
For a new Debian package use `sudo env LITE_NAS_INIT_SHARING=1 dpkg -i ./lite-nas.deb`
with the actual package filename.

Initialization creates empty directories under `/srv/lite-nas/shares` and
loopback-only configurations. SMB listens on 127.0.0.1 and NFSv4 on ::1.
The latter needs IPv6. Initialization stops before writing if a
different daemon configuration or existing NFS exports are detected. Configure
network listeners and client access deliberately before exposing new shares.
Package upgrades reuse saved roots and keep staged services disabled.

## Build and stage an existing setup

For a full LiteNAS deployment, provide the approved host directories:

```bash
sudo ./scripts/deploy-all.sh \
  --samba-root /path/to/smb-data \
  --nfs-root /path/to/nfs-data \
  --no-start
```

This stages the sharing containers together with Web Gateway and the admin panel.
Omit `--no-start` at cutover after the daemon configuration is ready and the
native units are stopped. Later deployments reuse both saved roots. Without
roots, deploy-all skips the sharing containers, so the Sharing pages cannot
load their inventories.

To update only the sharing stack or to supply a reviewed NATS authorization
file, use the sharing deploy script. Build its artifacts from the repository root:

```bash
./scripts/build-all.sh
```

This builds the sharing binaries alongside Web Gateway and the admin panel.
For a sharing-only build, run `./scripts/build-share-managers.sh`.

Stage the services with the approved host share directories and a reviewed
NATS authorization configuration:

```bash
sudo ./scripts/deploy-share-managers.sh \
  --artifacts ".build/all/linux-$(go env GOARCH)" \
  --samba-root /path/to/smb-data \
  --nfs-root /path/to/nfs-data \
  --nats-authorization /path/to/reviewed/authorization.conf \
  --update-gateway --no-start
```

Use the checked-in `configs/etc/nats-server/authorization.conf` if it is the
configuration you intend the host to use. For customized deployments, keep
the host's existing authorization rules and add the two manager identities
and the six Web Gateway publish permissions. Omit the option if the live
configuration already has the required rules.

The deployment builds `lite-nas/samba` and `lite-nas/nfs` with the
Debian-derived image tag, installs their units, and prepares their host
accounts, TLS credentials, logs, and configuration. Omit `--update-gateway` if the gateway and admin
panel are already current.

Each protocol runs one container containing the server and its Go manager.
`lite-nas-samba.service` starts the Samba container, and
`lite-nas-nfs.service` starts the Ganesha container and its private D-Bus
daemon. The associated `lite-nas-samba-manager.service` and
`lite-nas-nfs-manager.service` start their managers inside those same
containers with the dedicated account's UID and primary GID. Each manager
unit can be restarted or stopped independently. Stopping or restarting the
server unit also stops or restarts its manager. The manager refuses to run
as root or with additional supplementary groups.

The NATS identities lite-nas-samba-manager and lite-nas-nfs-manager subscribe
only to their own operations.

The containers run under `system-lite-nas-samba.slice` and
`system-lite-nas-nfs.slice`. Each unit uses Docker’s systemd cgroup driver
to place container processes in the slice. Both containers explicitly allow
71 MiB RAM and 71 MiB swap (`--memory=71m --memory-swap=142m`).
Their slices cap RAM at 72 MiB and swap at 72 MiB. Samba starts reclaim at
71 MiB and NFS at 64 MiB. The server and manager Docker launchers run in
`system.slice`, outside these container budgets, with launcher swap disabled.
Previously they shared the container slices' 79 MiB RAM and 16 MiB swap
budgets, causing sustained Samba reclaim stalls and OOM kills.
Both container slices cap tasks at 128 and CPU at one core.
Concurrent-client measurements still need to confirm capacity for each workload.

## Generate a Ganesha configuration from the native NFS server

Administrators can use **Sharing → NFS → Import legacy configuration**.
Upload `/etc/exports` and `/etc/nfs.conf`, or upload saved `exportfs -v` and
`nfsconf --dump` output to include the legacy host's drop-ins. The importer
identifies the NFS host root from the `fsid=0` export and returns a candidate
configuration and review notes. Download the candidate for the cutover
described below. The importer uses the same conversion rules as the CLI.

Before stopping or uninstalling native NFS, capture the active table and
effective settings on the production host:

```bash
sudo ./scripts/migrate-nfs.sh --capture-dir /root/lite-nas-nfs-migration
```

This works even when `/etc/exports` only has comments. It records
`active-exports.txt` from `exportfs -v`, `nfs-settings.conf` from
`nfsconf --dump`, and the available original files and drop-ins. The capture
command needs the native utilities, so run it while the exports are active.
Select the **exportfs -v** format to import the two captured files in the UI.
Keep the native packages installed until the converted exports have been
validated from clients.

Run the converter on the legacy host while its exports are active. For the
`/LiteNAS` layout and an all-IPv4 listener, run from the repository root:

```bash
sudo ./scripts/migrate-nfs.sh --nfs-root /LiteNAS --bind-address 0.0.0.0 \
  --output /tmp/ganesha.migrated.conf
```

The converter reads `exportfs -v` and the effective `nfsconf --dump` settings.
Omit `--bind-address` to use an existing single IP under `[nfsd] host`. A custom
listener port, NFSv4 minor versions, lease and grace times, scope, and managed
groups are translated when configured. Settings without a direct translation
are listed on stderr. The result serves NFSv4 over TCP. Unsupported export
policies cause the converter to stop before creating the candidate.

For an offline conversion, capture `sudo exportfs -v` and `sudo nfsconf --dump`
on the legacy host and pass the copies with `--exports-file` and
`--nfs-conf-dump`. The output is a new file and existing configs and services
stay in place. The command ships as Go source. To run it on a host without Go,
build it on a development machine, transfer the binary, and set
`LITE_NAS_NFS_MIGRATOR` to its absolute path when invoking the script.
For example, build for an ARM64 host from the repository root:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go -C services/share-managers build \
  -o /tmp/lite-nas-migrate-nfs ./cmd/migrate-nfs
```

Review the candidate, then install it as `/etc/ganesha/ganesha.conf` during
cutover with `--nfs-root /LiteNAS`. The migrated exports live in the host
configuration. The include for exports added later in the admin panel is kept
separate. Remount existing clients when changing from the kernel server to
Ganesha because server file handles and recovery state may differ.

## Configure the shares and cut over

- Each approved host directory is mounted at `/shares` in its container.
  Use the corresponding paths under `/shares` in the daemon configuration.
- `[sharing] protected_paths` in `/etc/lite-nas/samba-manager.conf` and
  `/etc/lite-nas/nfs-manager.conf` lists excluded, comma-separated host paths.
  The managers reject new shares at an excluded path, beneath it, or at an
  ancestor that would expose it. The host broker grants each protocol an
  individual bind mount for sources outside its existing configured root.
  For example, `/testpool` and `/testpool/dataset2` can be selected in the UI.
  Dynamic sources are mounted individually. A nested filesystem can be
  added as its own share. The brokers restore saved attachments during boot.

- For Samba, preserve the existing share names, Unix mappings, and passdb in
  `/etc/samba` and `/var/lib/samba`. Enable `registry shares = yes` so
  manager-created definitions coexist with file-defined shares. During a
  standalone migration, deployment grants the Samba manager access to the
  existing databases at their default paths.
- For NFS, convert the existing exports into `/etc/ganesha/ganesha.conf`.
  Preserve the client-facing pseudo-paths and client restrictions. Include
  `/var/lib/lite-nas/nfs/exports.conf` and reserve export IDs from 10000
  upward for the manager. For NFSv4 over TCP, set `Protocols = 4`,
  `Enable_UDP = false`, `Enable_NLM = false`, `Enable_RQUOTA = false`,
  and `Allow_Set_IO_Flusher_Fail = true` in `NFS_CORE_PARAM`. Managed
  exports use root squash and existing Unix UID/GID permissions. A blank client
  list allows any client that can reach the NFS listener.

During the cutover, stop the native share services and repeat the deploy
command without `--no-start`. Test both protocols from their intended
clients before removing the native server packages. Keep their configuration
and state for rollback until the cutover is verified.

## Troubleshoot sharing permissions

If the Samba unit reports `Samba account inventory cannot be read` or
`Samba manager cannot initialize its share registry`, check the directory
permissions and the ACLs on the existing databases:

```bash
sudo namei -l /var/lib/samba/private/passdb.tdb /var/lib/samba/registry.tdb
sudo getfacl -p /var/lib/samba /var/lib/samba/private \
  /var/lib/samba/private/passdb.tdb /var/lib/samba/registry.tdb
```

For an older standalone deployment, grant the manager search access on
directories it cannot already traverse and read/write access on the two
existing databases. Confirm the paths are local directories and regular
files before using these commands. Adapt the checks to the configured
state and private directories if the deployment uses custom paths.

```bash
for directory in /var/lib/samba /var/lib/samba/private; do
  if ! sudo runuser -u lite-nas-samba-manager -g lite-nas-samba-manager -- test -x "$directory"; then
    sudo setfacl -m u:lite-nas-samba-manager:--x -- "$directory"
  fi
done
sudo setfacl -m u:lite-nas-samba-manager:rw -- \
  /var/lib/samba/private/passdb.tdb /var/lib/samba/registry.tdb
sudo systemctl start lite-nas-samba.service
```

If an NFSv4 mount succeeds but reading a directory fails, compare the
client's numeric UID and groups from `id` with the NAS directory ACLs from
`getfacl -n -p`. The client needs search permission on each parent and read
and search permission to list a directory. Keep root squashing enabled.
The NFS page lists exports created through the manager. Verify migrated
exports in `ganesha.conf` by mounting them from an intended client.
