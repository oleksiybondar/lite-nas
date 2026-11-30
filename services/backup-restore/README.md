# Backup and restore

The service runs in Docker and manages selected host files and
`/var/lib/lite-nas/backup`. The host CLI sends authenticated NATS requests.

## Install locally

Run `sudo ./scripts/deploy-backup-restore.sh` from the repository root. The
script builds the service image and the host CLI, deploys configuration and the
NATS ACL, rotates missing certificates, loads the container AppArmor profile,
and starts the service. On a cross-host restore, rerun deployment to regenerate
`/etc/lite-nas/backup-restore.env` before starting the service.

Packaged specs cover the LiteNAS service and CLI configuration files plus
repository-managed NATS configuration and server certificates, LiteNAS transport,
auth and identity certificates, UFW, Postfix, rsyslog, systemd, AppArmor, and
logrotate files. The separate `logrotate` target captures `/etc/logrotate.conf`
and the complete `/etc/logrotate.d` directory; the existing `lite-nas` target
still captures its own logrotate rule for a focused restore. AIDE has its own
spec for its configuration and database.
Netplan has a separate spec for `/etc/netplan`; `backup all` skips it when that
directory is absent. Restoring its files does not apply network changes to the
running host.
USBGuard has a separate spec for its default daemon configuration and rule
file. Both files must exist for a snapshot. Restoring them does not restart
USBGuard or re-evaluate connected devices.
The `pam` target captures `/etc/pam.d` and `/etc/security`, including any
password-history data such as `opasswd` present there. The `auditd` target
captures `/etc/audit` and is skipped by `backup all` when auditd is absent.
The `ssh` target captures `sshd_config` and optional server drop-ins; it does
not capture host keys or client configuration. The `journald` target captures
the main config and optional `/etc/systemd/journald.conf.d` drop-ins. An absent
optional path is omitted from the snapshot and preserved if it appears later
before restore. Restoring these targets writes files but does not reload or
restart PAM consumers, auditd, SSH, or journald.
The `grub` target captures `/etc/default/grub`, optional
`/etc/default/grub.d` drop-ins, and `/etc/grub.d` scripts. It excludes the
generated `/boot/grub/grub.cfg`; after restoring source configuration, an
administrator must validate it and run `update-grub` before it affects boot.
The `nginx` target captures `/etc/nginx` and LiteNAS nginx TLS assets under
`/etc/lite-nas/certificates/nginx`. The `privilege-policy` target captures
sudoers and polkit rules; `kernel-hardening` captures sysctl, modprobe, and
module-load configuration. The `storage-recovery` target captures `/etc/fstab`
and optional `/etc/crypttab`; ZFS is excluded. The `time-sync` target captures
timesyncd or chrony configuration when present. Missing optional paths are
skipped, and a target with no present selections is skipped by `backup all`.
Restoring these files does not validate or activate the affected services;
review the restored policy before applying it on the host.
The `package-trust` target captures local APT sources, preferences, keyrings,
and update policy under `/etc/apt`. It excludes dedicated `auth.conf` files
and package-managed keyrings under `/usr/share/keyrings`. APT policy files may
themselves contain credentials. Restoring files does
not refresh package indexes or run updates.
The `ufw-rules` target exports enabled state, logging, default policies, and
UFW-managed rules as `ufw.json` in the archive. Its JSON can be merged through
the existing three-pane UI editor. Applying a resolved document validates and
replays it through UFW commands, replacing the CLI-managed rules and defaults.
The CLI's normalized `show added` report is parsed strictly; ambiguous quoting
or unsupported output fails the backup. Direct `merge` restore keeps live-only
CLI rules after the archived rules, while applying UI-resolved JSON replaces
the CLI-managed rule set.
The existing `ufw` file target still backs up `/etc/ufw/ufw.conf` separately.
Custom framework rules and app-profile files are outside `ufw-rules`.
The Cloudflared CLI validation and Tailscale CLI backup plugins have been
removed. Cloudflare tunnel files are backed up by the packaged file spec,
which selects `/etc/cloudflared` and the optional
`/etc/systemd/system/cloudflared.service.d` drop-in directory. Restore requests
a `cloudflared.service` restart. Tailscale's spec is no longer packaged, its
legacy plugin identifier is rejected, and config deployment removes old
`tailscale.conf` files retained from earlier dpkg installs.
Selections are individual files unless an application-owned asset directory is
included. The service validates packaged specs at startup.
The `journal-manager` file target selects `/etc/lite-nas/journal-manager.conf`
and requests a Journal Manager restart after restore. The shared `systemd` and
`apparmor` targets include its unit and profile. Journal records and the
package-managed sudoers rule are outside the Journal Manager file target.
The `before-startup` file target selects the root-owned
`/etc/lite-nas/before-startup.sh` host preparation script. Restoring it does
not rerun the one-shot unit; the script takes effect on the next boot or when
an administrator explicitly restarts `lite-nas-before-startup.service`.
Add one `<application>.conf` per additional host application:

```ini
[backup]
plugin=file
restart_units=example.service

[file.main]
path=/etc/example.conf

[directory.rules]
path=/etc/example.d
optional=true
```

`[file.*]` selects one file or symlink. `[directory.*]` selects the entire
directory tree. Paths must be clean absolute paths. A symlink snapshot includes
its chain and final regular file when the target is accessible. The packaged
ALSA `blacklist-oss.conf` link is saved and restored on its own. Its target stays
managed by the host package. Postfix backup and diff skip runtime sockets and
FIFOs in the Postfix spool. Replace restore
preserves those endpoints.
`optional=true` permits a missing selected path; at least one selected path
must exist to create a version. An optional path absent from a snapshot is
left alone during restore, including replace mode.

The `host_prefix` key in `[backup]` maps live paths to the Docker bind targets.
It defaults to `/mnt/host` in the image and `/` when run directly on the host.
Specs, archive members, and API responses continue to use host path names.
The service reads its configuration, recipes, and its own TLS material from
read-only mounts at their usual paths under `/etc/lite-nas`. It reads and
restores snapshot targets, including the recipe files stored in snapshots,
through the prefixed host mounts. Restart the container to load restored
configuration and recipes.

Deployment records the host root UID and primary GID in `backup-restore.env`.
Docker uses those numeric IDs in the host user namespace with no supplemental
groups. Root and the listed capabilities let restore recreate file ownership
and apply UFW policy. The service's own recipe covers its configuration,
unit, identity file, AppArmor profile, Log Analysis rule, and lock setup.

For custom backup targets, add any necessary Docker bind mounts under the
configured host prefix and allow the paths in
`/etc/apparmor.d/local/lite-nas-backup-restore-container`. Mount parent directories
for file restores so the service can create temporary `.restore-*` siblings and
rename them into place. Restart the service after changing specs or confinement
rules. Keep the backup store outside selected directories.

## CLI

Run the CLI as your own user. It prompts for a username and password, then
keeps only the short-lived access token under `/run/user/<uid>/lite-nas` with
owner-only permissions. When that token is no longer valid, it prompts again.
The service authorizes the authenticated user's role for every operation:

```text
backup-restore-cli applications
backup-restore-cli backed-up
backup-restore-cli backup lite-nas
backup-restore-cli backup all
backup-restore-cli versions lite-nas
backup-restore-cli diff lite-nas VERSION
backup-restore-cli restore lite-nas VERSION replace
backup-restore-cli restore lite-nas VERSION merge
backup-restore-cli restore-by-name lite-nas "release name" replace
backup-restore-cli restore-by-name all "release name" merge
backup-restore-cli merge lite-nas VERSION
backup-restore-cli merge resume SESSION_ID
backup-restore-cli merge discard SESSION_ID
```

`restore-by-name` uses an exact name match and selects the newest matching
version for each application. The `all` form skips configured applications
without a match and reports each completed, skipped, or failed restore.

`diff` reports changed paths without their contents. `replace` removes live
entries absent from selected directory snapshots; individual file selections
never remove neighboring files. `merge` preserves extra live entries while
restoring archived content at selected paths. After a successful restore, the
service requests a restart for each `restart_units` entry through Services
Manager. Restart failures are returned as warnings because the files have
already been restored. An empty `restart_units` value explicitly selects no
restart for targets without a defined service action. Automatic key-aware INI
merging remains future work.
`merge APP VERSION` starts one service-owned text merge session. The CLI opens
private snapshot, result, and current copies in `$EDITOR` (`vi`, `vim`, `nvim`,
or `nano`); edit the result copy. After upload, choose `apply`, `save`, or
`discard`. `apply` writes resolved files live and requests configured service
restarts; `save` creates a new snapshot without changing live files. A session
remains available until one of those actions succeeds or the service restarts.
Use `merge resume SESSION_ID` after an interrupted editor, or `merge discard
SESSION_ID` to release it. Only one session can exist at a time. The service
limits text files to 1 MiB each, a session to 512 files and 32 MiB of inputs, and each NATS
transfer chunk to 64 KiB.
The CLI forwards the user's administrator access token to the backup service;
the service uses the same token for Services Manager restart requests.

The Admin Panel starts background backup tasks through the Backup and Restore
service and polls their task ID for state and progress. Task snapshots are
stored under the configured backup store's private `.tasks` directory, survive
browser refreshes, and are marked failed at service startup if they were
interrupted by a service restart. The synchronous backup RPCs remain available
for the CLI.

Versions are ordinary `tar.gz` archives with host paths stored without the
leading slash, such as `etc/logrotate.d/lite-nas`. They can be inspected and
extracted manually on another host. Treat archives as sensitive: they may
contain secrets. Restores validate archive paths against the current installed
spec and reject an older version whose selected paths no longer match. The
service limits a regular file to 128 MiB and total uncompressed content to
1 GiB. Stored versions remain listable if a spec is removed, but restoring
them requires a compatible installed spec. The current installed spec controls
which services are restarted; archive metadata records the list for inspection.
