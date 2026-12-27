# Dockerized Services

## Image contents and lifecycle

The application executable, scripts, and runtime dependencies belong in the
image. Host mounts provide only configuration, credentials, data, devices, and
sockets needed by the running service. Compatible service images extend the
hardened `lite-nas/lite-nas-base` image and add their own application files and
service account. A different base needs a documented reason and a build plan.
The host may temporarily produce a binary while assembling an image, but the
running container must execute the copy installed in the image.

Treat the image build as a staged chain. Stage 0 is the internal
`lite-nas/lite-nas-base` starting point; optional intermediate stages add
reusable components shared by one or more final images. The final stage is the
deployable artifact. It may be a support-service image (for example, Nginx,
NATS, or Postfix) or an application image containing its runtime dependencies
and LiteNAS executable. Intermediate stages are not independently deployed
unless explicitly documented as reusable runtime images. Build, tag, package,
load, and start the final image that the systemd unit references.

Cleanup applies to disposable build containers, dangling intermediate layers,
and obsolete image versions only after confirming they are not referenced by
an installed package, running unit, or rollback plan. Preserve the final images
needed for deployment and rollback, packaged image archives, named volumes,
and all host-mounted configuration, credentials, logs, and application data.
Do not use broad Docker cleanup that removes volumes or unreferenced images
without checking those retention requirements.

Docker Manager prunes only unused, untagged images carrying
`org.lite-nas.origin=lite-nas`. Tagged images remain available even when no
container exists. Container and network cleanup require the explicit
`org.lite-nas.cleanup=disposable` label. Stopped model image holders and
LiteNAS deployment networks are excluded from those cleanup actions.

The host AIDE policy hashes containerd image blobs. For classic `overlay2`,
deployment generates rules for the layer IDs in Docker's image layer database;
container writable layers are excluded. Image loads and builds refresh that
rule list, while acceptance of a changed AIDE baseline remains an operator
decision. This protects stored image bytes. It does not verify which image tag
a unit starts or independently hash containerd's unpacked snapshots; those
require a separate runtime image identity and filesystem check. The Integrity
container binds the Docker data directory read-only without its nested mounts
so Docker mount churn stays outside the AIDE view.
Do not combine Docker's `bind-recursive=readonly` option with
`bind-propagation=rslave`; Docker rejects that combination. RBAC, Stream
Service, Disk Metrics, and Sensor Monitor need newly mounted host filesystems
to propagate into their containers, so they use a read-only host-root bind
with `rslave` and rely on their AppArmor profiles to deny writes below
`/mnt/host`. Switching these binds to `rprivate` would permit recursive
read-only mounts but hide host mounts added after the container starts.

The shared Ubuntu base installs a host-independent APT policy with 30-second
HTTP/HTTPS transport timeouts and seven fetch retries. If any index still
fails to download, APT stops before package installation. Each APT update
and install step has a 900-second wall-clock deadline, including retries.
If DNS or mirror access remains unavailable, retry the build after network
recovery. Docker can reuse completed layers.

The units also use `--read-only` to prevent normal writes to the container
root filesystem. This does not make writable host mounts or Docker's storage
itself immutable. The AIDE package, its host configuration and database, USBGuard, and rsyslog
remain host-managed; LiteNAS runs its AIDE integration and USBGuard client in
containers. No per-container AIDE database or rsyslog daemon is needed. See [Security
Hardening](./security-hardening.md) for the host and container control boundary.

The application runs in the foreground. Each service image currently uses a
direct, exec-form Dockerfile `ENTRYPOINT`: Go binaries start directly, and model
images start their Python interpreter with the service module as an argument.
The model base images are build layers and are not launched as services. A
startup script is useful only when the image must prepare state before the
application runs; if one is introduced, it must end with `exec` of the
application. Direct entrypoints avoid adding a shell to the service AppArmor
profiles. Do not use `-it`, background the application, or swallow stdout and
stderr in a systemd service.

In a systemd unit, `docker run` options appear before the image reference.
Arguments after the image reference belong to the image's `ENTRYPOINT`.
The caption and vector workers pass `captions` and `vectors` there; the other
images need no application arguments because their entrypoints and mounted
configuration identify the service. Split long `ExecStart=` commands across
lines with systemd's trailing `\` continuation, keeping each Docker option
and its value together. This is systemd unit syntax, not a shell script.

The systemd units use attached `docker run`. The Docker client exits when the
container stops and reports the container's exit status; its attached output
goes to the unit journal. This applies to application output written to stdout
and stderr. Docker's logging driver may also store those streams separately;
selecting `journald` as a Docker logging driver is a distinct configuration
choice.

### Container CPU controls

The integrity scanner uses the default CPU and I/O weights across all
profiles. Each profile caps the integrity slice at a 200% CPU quota and
sets memory limits for the available RAM.

File Service and Stream Service have separate container slices:
`system-lite_nas_file_service.slice` and `system-lite_nas_stream_service.slice`.
In every performance profile, each slice's `CPUQuota=200%` caps its container
and helpers at two logical CPUs' worth of time. `CPUWeight=100` is the default
relative share under contention, not another limit. Check the slice rather
than the Docker launcher: Docker can report no explicit container quota while
the parent slice still enforces one.

On cgroup v2, sample these counters before and after the same transfer
workload to check whether the quota is limiting throughput:

```bash
for unit in system-lite_nas_file_service.slice system-lite_nas_stream_service.slice; do
    slice=$(systemctl --no-pager show -p ControlGroup --value "$unit")
    if [[ -n "$slice" ]]; then
        printf '%s\n' "$unit"
        cat "/sys/fs/cgroup$slice"/{cpu.max,cpu.weight,cpu.stat}
    fi
done
```

Compare the change in `usage_usec` with elapsed time and payload bytes, and
check whether `nr_throttled` and `throttled_usec` increased. Measure full
downloads, high-offset range reads, and server-side copies separately:
they exercise different code paths. For ranges, compare equal payload sizes
at offset zero and near the end. HTTP range reads and Moments source-chunk
reads currently stream and discard the prefix, so CPU and I/O can increase
with the offset even if the response size stays the same.
Stream Service already seeks for original playback. Measure originals, video
transcodes, and HEIC previews separately; see the [Stream Service Raspberry Pi
playback check](../services/stream-service/README.md#raspberry-pi-playback-check).

Recovery access has higher relative CPU and I/O weights. `ssh.service` has a
32 MiB memory minimum and a negative OOM score adjustment; `user.slice` has a
128 MiB memory minimum for interactive sessions. These cgroup protections
improve recovery odds under pressure but cannot guarantee access during kernel,
hardware, network, or storage failures.

### Container memory budgets

Docker `--memory` limits container RAM. Docker `--memory-swap` is the
combined RAM-plus-swap limit, not a swap-only limit. Application slices use
`MemoryMax = --memory + 1 MiB` and
`MemorySwapMax = --memory-swap - --memory + 1 MiB`. Both limits apply
cumulatively; the extra 1 MiB does not increase Docker's own allowance.
Docker launchers stay in `system.slice`, outside application slices, while
`--cgroup-parent` places the actual containers in their application slices.
Launcher `MemorySwapMax` does not control container swap in this layout.

Ordinary services explicitly allow as much swap as RAM. Existing
`MemoryHigh` reclaim thresholds are retained unless they exceed the new RAM
cap. PostgreSQL remains swap-free at both boundaries. Antivirus retains its
Docker RAM and implicit swap allowances, with a 1200 MiB slice reclaim
threshold; its scanner and updater share one aggregate slice budget.
The user-facing parent slice allows 512 MiB RAM and 481 MiB swap across
its children. In the 4 GB profile, the model parent allows 1280 MiB RAM and
512 MiB aggregate swap; its RAM cap scales with larger profiles, while its
swap cap remains fixed. Model workers share a 100% CPU quota and I/O weight
of 10. Their Docker OOM score adjustment makes them preferred victims under
host-wide memory exhaustion. Workers do not restart automatically after
failure. Aggregate parent slices do not correspond to one Docker command and
therefore do not use the single-container formula.

Translation and vectors each allow 96 MiB RAM and 1024 MiB swap:
`--memory=96m --memory-swap=1120m`, with slice maxima of 97 MiB RAM
and 1025 MiB swap. Captions retains 128 MiB RAM and 2048 MiB swap;
its peak depends on image size. These are configuration limits, not
validated workload capacity guarantees. Model loading and inference must
be checked on the target host; swap cannot replace every resident allocation.

### Performance profiles

The default `4gb` profile is the Raspberry Pi 4 GB baseline. The `8gb` and
`16gb` profiles multiply container RAM limits by two and four respectively;
`16gb` also suits larger hosts, leaving their remaining RAM for auxiliary
services. These are limits, not reservations or workload capacity guarantees.
Docker combined RAM-plus-swap limits are recalculated accordingly. The model
parent's aggregate swap cap remains 512 MiB across profiles; host swap and zram
settings are unchanged. Slice reclaim thresholds and aggregate RAM caps scale
with the profile; individual slice RAM caps retain their one-MiB margin.

Run `sudo set-lite-nas-performance-profile 8gb` to switch, or omit the profile
to select it interactively. The command replaces installed managed service and
slice files, including installed optional containers, and the sensor monitor
launcher. It stops affected running services and their active reverse service
dependencies, reloads systemd, and starts them in systemd dependency order.
Expect service downtime, including file sharing and tunnels. Inactive services
are not explicitly started, although systemd can start required dependencies.
On failure, the command attempts to restore the previous files and running
services and reports the failure.

The selection is saved in `/etc/lite-nas/profile.conf`:

```ini
[performance]
profile=8gb
```

An absent file means `4gb`; malformed configuration is rejected, not silently
replaced. Deploy All and Debian post-installation install all three file sets
under `/var/lib/lite-nas/performance-profiles` and reapply the saved selection.
`--configured` applies that selection without prompting, and `--no-restart`
stages files only (used by no-start and package-validation deployment).
The configuration is included in backup selections. After restoring, reapply
the configured profile before starting services.

The checked-in sets under `configs/performance-profiles` are generated from
the canonical 4 GB units, optional-container units, and sensor monitor launcher.
After changing those sources, run
`bash scripts/generate-performance-profiles.sh` and include the regenerated
files in the change. Antivirus keeps its original swap-only allowance even
though its baseline Docker swap limit is implicit. PostgreSQL remains swap-free.
Switching replaces entire managed unit files; keep operator overrides in
systemd drop-ins and ensure they do not conflict with profile limits.

Containers share the host kernel; they do not have independent `dmesg`,
journald, or audit logs by default. Do not mount the host's entire `/var/log`,
`/dev/kmsg`, or journal into a container to create per-container system logs.
Host kernel messages are ingested once by host rsyslog through `imklog`.
Container-specific security events come from tagged application logs and
container-specific Log Analysis rules. `/var/log/container-logs/<container>/`
is a legacy migration and rotation path, not the current destination for
container logs.

Application logs configured for file output use individual writable bind
mounts under the host's `/var/log/lite-nas` directory. Deployment creates each
file with its runtime account ownership (root for Auth Service, Users Manager,
and ZFS Manager), rejects non-regular files, and repairs ownership and mode on
upgrades. AppArmor permits only each service's file. Dockerized LiteNAS
applications mount their individual host log file at
`/var/log/<service>.log` in the container. The host's `lite-nas` logrotate rule
truncates these files daily and retains seven days of compressed archives.
When adding a file log, verify its host path matches a logrotate rule, adding a
rule if needed. Container stdout and stderr remain attached to systemd and
available in the host journal, whose persistent and runtime storage modes each
have a 50 MiB journald limit and are vacuumed daily
by the host timer. Journal capture and application file logging serve different
outputs. These are host-wide limits and vacuuming, not independent
per-container journal quotas; do not install a separate per-container vacuum
job. The journald configuration and vacuum service/timer are host configs and
must remain included in backup/restore. Each Python model
worker also has one host log file for its service and RPC failures. Workers use
the shared Moments logging level and RFC 5424 format, with a fixed file path
for each worker rather than the API's `file_path`. On upgrade, deployment
migrates the previous stdout/stderr defaults of the three newly file-logging Go
services to `output=file`; their merged config supplies the corresponding
`file_path`.
Deployment rejects a custom output or file path that does not match the
single-file mount, so it cannot start with logs pointing at an unmounted path.

The Moments API, media processor, and model images extend the shared base.
Docker Manager still uses a `scratch` image, whose direct exec-form entrypoint
already runs the binary in the foreground. The shared base, Moments, and ZFS
images use Ubuntu 26.04. The internal `lite-nas/lite-nas-zfs` stage extends
Stage 0 with the pinned Ubuntu ZFS utilities and `util-linux`; the ZFS Manager
and ZFS Metrics final images share it. The intermediate stage is not deployed
on its own. ZFS Manager retains its documented root/host-namespace exception
for management operations, while ZFS Metrics runs as its mapped non-root host
identity with only `/dev/zfs` and the read-only metadata mounts it needs.
Docker Manager's base remains a separate decision. The ZFS Debian package
includes the ZFS Metrics executable only inside its final image archive; it
does not install a host executable for the containerized service. ZFS Manager
still carries a host copy as image-build input, while its service executes the
copy installed in its final image.

The RBAC service, system and security email notifiers, system and security
logging managers, Process Metrics, System Metrics, Network Metrics, and Log
Analysis now have direct Stage 0 to final images. Their Debian package contains
the final image archives rather than duplicate host executables; the local deploy path builds
those images from temporary binary inputs. Their dedicated host environment
files supply the numeric UID/GID and required supplementary groups to systemd,
and the backup targets include those files and persistent manager databases.
The managers write only to their own database and log directories; both
notifiers reach the loopback SMTP listener and NATS over the host network.
These Go services handle SIGTERM directly as PID 1; they do not need a
separate Docker init executable.

File Service and Stream Service also run from final Stage 0-based images; the
images contain the Go services, and File Service additionally contains its
`lite-nas-file-writer` helper. These executables are image contents, not host
runtime dependencies. Stream Service's image supplies FFmpeg with `libx264`,
`ffprobe`, and `heif-dec` with `libde265`, so neither codec package is required on the
host. Both services map host-absolute request paths through the deployed
`host_prefix=/mnt/host` only at filesystem boundaries, preserving host paths
for RBAC decisions and API responses. Their systemd units map the dedicated
host UID/GID and only the required supplementary groups through generated
environment files. Stream Service receives a read-only host-root bind with
`rslave` propagation; its AppArmor profile denies writes to the host tree.
File Service needs a writable host-root bind for authorized file mutations,
and uses Docker init to reap file readers orphaned when requests end early.
It has distinct AppArmor profiles for its main process, fixed
user-scoped commands, and writer helper. Keep its narrow sudoers rules and
per-operation RBAC and Unix-identity checks in place; the writable mount alone
does not authorize an operation. Both final image archives are included in the
single LiteNAS package, and image deployment refreshes the host AIDE
image-content rules.

Process Metrics, System Metrics, and Network Metrics read host `/proc` through
read-only binds under `/mnt/host/proc`; their deployment changes the shared
`host_prefix` from `/` to `/mnt/host`. Process Metrics also reads the host
`/etc/passwd` read-only to resolve process UIDs. It inspects host process
command lines, executable and working-directory links, and file-descriptor
counts, subject to the service account's Unix permissions and the host's
procfs restrictions. It receives no extra capabilities or host device access.
Its host-network access is required for loopback NATS; systemd IP restrictions
on the Docker client do not constrain the daemon-created container.
System Metrics reads host `/proc` at `/mnt/host/proc`. Network Metrics
binds host PID 1's network counters at `/mnt/host/proc/net` so they report the
host's network namespace. It mounts host `/proc/softirqs` and `/sys` read-only.
Both use
`host_prefix=/mnt/host` in deployed container configuration; their source
host configuration uses `/` for native execution. Neither collector reads
`/dev`, so no host device tree is mounted. Host rsyslog sends newline-framed
JSON to Log Analysis at `172.30.80.2:1514` over `lite-nas-logs`. The container
binds only that address and publishes no port. The host firewall limits
forwarding to the root and syslog socket UIDs and blocks routing through the
logging bridge. The rsyslog action retains its disk-assisted retry queue. The new
per-service Log Analysis rule drop-ins match explicit structured security
audit events, not ordinary application errors. Process Metrics currently emits
no security-audit events, so its drop-in registers the log source without
adding an incident rule.

Disk Metrics and Sensor Monitor use the shared `host_prefix` setting. Their
packaged source configuration uses `/` for native execution; deployment
migrates it to `/mnt/host` for the container. Both bind the host root read-only with `rslave` propagation so host mount
points remain visible. Their AppArmor profiles allow only read access under
`/mnt/host`, including on propagated submounts. This intentionally exposes
host filesystem names and metadata to Disk Metrics, which must call `statfs`
for each host mount. Sensor Monitor reads only the required sysfs and firmware
paths. Its small host-side Bash launcher
execs attached `docker run` and conditionally supplies existing Raspberry Pi
device nodes and the numeric `video` GID; the container itself runs the Go
application directly as the mapped non-root identity. No `vcgencmd` or
application executable is mounted from the host.

The System Service Monitor, Service Watchdog, and Services Manager each have a
separate Stage 0-based image, systemd unit, host environment file, and
container-specific AppArmor profile. They mount the host system bus for
systemd operations and the read-only `/run/systemd/system` directory. Their
applications run as mapped non-root host identities after a short-lived root
`setpriv` entrypoint. Watchdog receives Polkit permission to start any valid
`.service` unit; its own configuration limits normal recovery attempts to
configured units. Services Manager receives permission for
start/stop/restart on valid service units; enable/disable and Watchdog-policy
requests run through the existing bounded Services Manager worker. Its
dedicated host account receives systemd's broad `manage-unit-files` Polkit
action because systemd supplies no operation or unit details for this check;
the grant therefore includes unit-file operations beyond enable/disable and
systemd's policy also implies related unit-management and daemon-reload
authorizations. It must be treated as a compromise-impact tradeoff. Watchdog policy is stored in
a dedicated host INI file in a directory mounted read/write only by Services
Manager and read-only by Watchdog. The worker atomically replaces that file,
restarts Watchdog, and restores the previous policy if restart fails. Neither
container mounts `/run/systemd/private`.

The three images use the systemd client package; `util-linux` supplies
`setpriv`. No additional intermediate image stage is used: the final service
archives are packaged separately, so a shared stage would not reduce the
package archives and would add a build/load dependency.
Each service has an individual host log file forwarded by rsyslog and a
dedicated Log Analysis rule for its explicit security-audit events. Host
systemd remains responsible for service lifecycle and is not run inside any
container.

The host retains AIDE and USBGuard packages: AIDE supplies host
configuration/database paths while its LiteNAS checks run in the Integrity
image, and USBGuard's daemon remains host-side while USB Manager runs the
image-local client over its IPC socket. The deployment disables AIDE's
independent scheduled checks, but does not remove either host package.
Antivirus and its signature updater share a LiteNAS image with ClamAV
preinstalled; the host retains the ClamAV configuration, account, and
signature database as mounted state.

Every Dockerized application has a host environment file referenced by its
systemd unit. Deployment resolves the actual host service account UID and
primary GID, plus only required supplementary GIDs, into that file; the unit
passes those numeric IDs to Docker rather than assuming image account IDs match
the host. Keep each environment file in the corresponding backup/restore
specification and permit the backup service to restore it. These IDs are
host-specific: after restoring onto a different host, regenerate the file from
that host's service accounts before starting the container. Stop affected units
while cross-host identity files are being restored or regenerated.

The old host-executable Moments AppArmor profile is not packaged. During an
upgrade, Moments deployment stops the old unit, unloads that profile, removes
its file, and then uses the five corresponding container profiles. The AppArmor
backup target selects those container profiles.

Nginx uses the repository-built `lite-nas/nginx:<version>` image derived from the
shared `lite-nas/lite-nas-base:1.0.0` Ubuntu 26.04 image and installs Nginx
from Ubuntu's `nginx` package. Postfix follows the same base-image chain and
installs Ubuntu's `postfix` package; neither service image compiles the service
from source or inherits an upstream application image. Each final image is
built from the shared base through a service-package stage. The package builder
saves each final image in the single LiteNAS package, and deployment loads it
before starting the unit. For a local installation, run
`sudo ./scripts/install-nginx-container.sh`. That script builds the shared
base and Nginx image, installs the LiteNAS files in `/etc/nginx`, checks the
container configuration, removes the host Nginx package without purging
`/etc/nginx`, and starts `lite-nas-nginx.service`. The container uses a
named `lite-nas-nginx` account in the image and the dedicated host numeric
UID/GID on the host. Host networking is needed for the existing loopback-only
upstreams and listeners; `NET_BIND_SERVICE` permits the non-root process to bind
ports 80 and 443. Docker's user namespace is set to `host` so certificate and
log ACLs resolve to the intended host identity. The AppArmor profile limits
filesystem access to the mounted configuration, certificate files, static
assets, temporary files, and two log files. Access log entries omit query
parameters and request bodies. Explicit 401 and 403 responses are forwarded
from the access log to Log Analysis. The Docker image is covered by the same
containerd blob and generated classic overlay2 AIDE rules as other images;
the baseline is accepted by the operator after deployment.

The Nginx unit disables Docker's separate log driver; attached output still
reaches the systemd journal, and application access and error logs remain in
their host files. The image does not need a logrotate or journal vacuum process.

NATS installs Ubuntu's `nats-server` package in a final image based on the
shared LiteNAS base; it does not copy a binary from an upstream image or build
NATS from source. Postfix uses Ubuntu's package as described above. The NATS
and Postfix image archives are included in the LiteNAS package. Ubuntu 26.04's
repository currently supplies NATS 2.10.27, rather than the previous upstream
image's 2.15.3; verify application compatibility before deploying the package
version change. For a local installation, run
`sudo ./scripts/install-infrastructure-containers.sh`. It removes the host
packages without purging their configuration or queue, then builds the images,
validates NATS configuration, and starts the container services. NATS keeps its
existing `nats-server.service` name, TLS files, and `nats` host account during
migration. Startup provisions the [internal NATS bridges](#internal-nats-bridges)
and loads the monitoring bridge firewall. The NATS backup recipe includes the
role configurations, server and transport certificates, and the broker restart
list. The systemd and AppArmor recipes include the broker unit and profile.

Postfix keeps its `postfix.service` name, local SMTP listener,
relay settings, aliases, queue, and local mailboxes. Its container reads the
host account database so local delivery resolves the same recipient UIDs.
The infrastructure installer requires LiteNAS 0.42.0 or newer before removing
host packages, because older package metadata depends on those services.
`scripts/deploy-all.sh` is a source-based local test path: after validating the
exact APT plan and before deployment, it may non-purging remove the installed
LiteNAS package and `bsd-mailx` along with the legacy host services. It refuses
the removal if APT proposes additional removals or package installations, or
if LiteNAS owns non-conffile paths under `/etc`. The package remains uninstalled
after a local source deployment; install a `.deb` separately when needed. The
source deploy stops active legacy host services and repository-defined
Docker-backed units before replacing AppArmor policies. It builds or loads
current service images, removes obsolete host binaries for services that no
longer need them, and unloads renamed host AppArmor profiles before loading the
container profiles used by their Docker units.

NATS runs as its dedicated host UID/GID with a read-only root filesystem and
only `/var/log/nats-server.log` writable, mapped to
`/var/log/lite-nas/nats-server.log` on the host. Its CPU ceiling is 200%.
The NATS unit mounts each required configuration
and certificate file separately, excluding the certificate authority private
key. The Postfix image defaults to the unprivileged `postfix` account for
direct image runs, but the systemd unit explicitly starts its master as root.
The master needs root in this deployment to bind port 25, manage the existing
host queue, chroot workers, and switch to local-delivery identities; worker
processes drop to their configured privileges. The unit grants only the listed
capabilities. Both use host networking for existing
loopback clients and `--userns host` for bind-mount ownership. Their AppArmor
profiles restrict mounted paths. Their individual log files feed rsyslog Log
Analysis for explicit NATS permission violations and rejected Postfix relay
attempts. Postfix mounts `/var/log/lite-nas/postfix.log` at
`/var/log/postfix.log`; its CPU ceiling is 100%. The host rotates these LiteNAS
application files daily and retains seven days of archives.

## Mount and privilege inventory

| Service | Host resources | Purpose and privilege |
| --- | --- | --- |
| Docker Manager | `/var/run/docker.sock`, read-only host cgroup tree, `docker-manager.log` | Calls the local Docker Engine. Socket access can control the host daemon; the service alone receives the `docker` GID and its AppArmor socket rule. AppArmor permits reads of Docker cgroup CPU, RAM, and swap counters. Its application log is a single writable host file. |
| Nginx | `/etc/nginx`, TLS certificates, static assets, and dedicated logs. Uses `lite-nas-host`, `lite-nas-http`, both tunnel bridges, and the host user namespace. | The host relay carries LAN HTTPS and loopback HTTP. Tunnel traffic reaches the Nginx listeners on the tunnel bridges directly. The isolated HTTP bridge carries upstream requests. Its two logs are its only persistent writable mounts. |
| NATS | Read-only NATS configuration, account policies, and serving certificates, plus its individual log file | One non-root container attaches to the NATS bridges and publishes TCP 4222 on host loopback. The server CA private key stays on the host. |
| Backup and Restore | Host `/etc`, `/var/lib` (non-recursive), `/var/lib/lite-nas`, `/var/spool`, and `/var/mail` at corresponding paths under `/mnt/host`. Read-only service configuration, recipes, and service TLS inputs at their usual paths. Separate log, UFW lock, and xtables lock mounts. Host network and user namespace. | Restore needs writable configuration directories for atomic sibling renames and writable state for snapshots, selected application state, AIDE, and mail. Root with CHOWN, DAC_OVERRIDE, and FOWNER preserves host ownership and modes. NET_ADMIN and NET_RAW apply UFW to the live firewall. Docker's default system-path filtering is relaxed for UFW network sysctls. The container profile limits sysctl writes to `/proc/sys/net` and confines access to selected host paths. Deployment regenerates `backup-restore.env` from the host root UID and primary GID. Docker receives no supplementary groups. |
| Postfix | Host account database, `/etc/aliases*`, `/etc/postfix`, `/var/spool/postfix`, `/var/lib/postfix`, `/var/mail`, `/var/log/lite-nas/postfix.log`; host network and user namespaces; listed root capabilities; 100% CPU ceiling | Preserves local delivery, relay configuration, and queued mail. Master starts as root and drops worker identities; the queue, data, aliases, mailboxes, and individual log file are writable host mounts. |
| Antivirus | Host `/` mounted read-only at `/mnt/host` with `rslave` propagation; `/etc/clamav`, `/var/lib/clamav`, host account files, `/run/dbus/system_bus_socket`, `antivirus.log`; host network and user namespace; `CAP_DAC_READ_SEARCH` | ClamAV is preinstalled in the image. The host ClamAV package supplies the mapped account, configuration, and database directory; its daemon is disabled. Scans host mount paths through `host_prefix=/mnt/host`; read-only slave propagation exposes subsequently mounted filesystems. The mapped non-root service can invoke only fixed ClamAV scans and updater D-Bus calls through sudo. AppArmor restricts system-bus access to the systemd peer. The scanner uses the one DAC-read capability because ClamAV's access checks otherwise reject protected host files. The updater uses the same image, writes only the host signature directory, and sends output to the systemd journal. Its systemd timer checks for signature updates hourly; signature data is regenerated rather than backed up. |
| Auth Service | Host `/etc`, `/var/lib/faillock`, `/var/lib/lite-nas-auth`, read-only CrackLib dictionary, `auth-service.log`; authentication bridge, host user namespace, root runtime | Authenticates through host PAM, issues tokens, and owns sessions. Its existing password change RPC uses host PAM; it never creates or removes accounts. Writable `/etc` permits PAM to replace shadow atomically. |
| RBAC Service | Host `/` mounted read-only at `/mnt/host` with `rslave` propagation; read-only host passwd/group/NSS and sudo policy files; service config, transport identity, and `rbac-service.log`; authentication bridge and host user namespace | Maps absolute request paths through `host_prefix`, then reads host metadata and ACLs with `stat`, `getfacl`, and `id`. Its `lite-nas-fs-rd` group preserves read/traverse access on provisioned storage; the bind is read-only and AppArmor denies writes under `/mnt/host`. A separate AppArmor profile confines the setuid `sudo -n -ll -U ...` policy query; its image-local locked shadow entry supports account validation without mounting host password hashes. Sudo does not execute the requested command or access `/mnt/host`. `SETUID`, `SETGID`, and `AUDIT_WRITE` are added for that child profile so sudo can transition and write its audit record; the main profile denies use of all three. |
| File Service | Host `/` mounted at `/mnt/host`; config, read-only host account/sudo files, transport identity, upload state, `file-service.log`; HTTP and operational bridges and host user namespace | Runs as the mapped non-root File Service account with the `lite-nas` and storage read groups. An image-local locked shadow entry lets sudo validate the service account without mounting host password hashes. The host-root bind is writable for operations that pass RBAC, Unix identity, service path policy, sudoers, and AppArmor checks. Its image contains the service and writer helper; neither is installed as a host executable. |
| Stream Service | Host `/` mounted read-only at `/mnt/host` with `rslave` propagation; config, read-only host account/sudo files, transport identity, `stream-service.log`; HTTP and operational bridges and host user namespace; bounded CPU/memory and private temporary filesystems | Runs as the mapped non-root Stream Service account with required read groups. An image-local locked shadow entry lets sudo validate the service account without mounting host password hashes. The image contains FFmpeg/libx264 and HEIC/libde265 support. Host media paths remain host-absolute for authorization and are mapped only for reads; AppArmor denies writes under `/mnt/host`. |
| ZFS Manager | `/dev/zfs`, host `/dev`, `/proc`, `/sys`; host PID and user namespaces; `SYS_ADMIN` and `SYS_CHROOT`; `zfs-manager.log` | Reaches the host ZFS module and enters the host mount namespace/root to execute host ZFS tools. This is intentional host-level privilege. Its application log is a single writable host file. |
| Users Manager | Host `/etc`, `/home`, `/var/lib/faillock`, read-only CrackLib dictionary, `users-manager.log`; host user namespace and root runtime | Creates and removes local host accounts and changes passwords through the host PAM policy. `/etc` must be a directory mount so account tools can atomically replace passwd, group, shadow, and gshadow files. AppArmor allows the corresponding fixed lock-file link and cleanup operations without wildcard file-write access under `/etc`. Root with narrow capabilities and AppArmor has direct host account authority; `/home` is writable to create account homes. This is intentional host-level privilege. |
| Moments API | Config, signing certificate, transport identity/trust, city data, SQLite state, `moments.log` | Reads configuration and trust material; writes only its state and single log-file mounts. |
| Moments media processor | Config, transport identity/trust, `moments-media-processor.log` | Fetches source media through File Service; no host media directory is mounted. Its application log is a single writable host file. |
| Moments model workers | Config, transport identity/trust, dedicated model directories, one log file per worker | Reads model weights and File Service data; the vector worker's model directories are mounted writable for managed model updates. Caption, vector, and translation errors go to their respective host log files; uncaught output remains in the journal. |
| System/security email notifiers | Config, service transport identity, read-only templates, individual container log directories; host network | Run as mapped non-root identities; send to local SMTP and NATS without a host binary or writable config. |
| System/security logging managers | Config, transport identity/trust, signing verification certificate, individual SQLite and container log directories | Run as mapped non-root identities. The system manager uses the operational bridge. Only their own state and log directory mounts are writable. |
| Samba | Approved share tree at /shares, read-only host Samba configuration and account mappings, writable Samba database directory, manager transport identity and log; host network and user namespace | SMB uses the host network for client connections and preserves host UID/GID ownership and ACLs. The launcher and smbd start as root so they can assume client credentials. The manager runs with its dedicated host UID and GID and an empty supplementary group list. |
| NFS | Approved share tree at /shares, read-only Ganesha configuration and host account mappings, export state, client recovery state, manager transport identity and log; host network and user namespace | Ganesha uses host UID/GID ownership and NFS client source addresses. The VFS backend uses DAC_READ_SEARCH for file handles and DAC_OVERRIDE to reopen client-owned files for NFSv4 locks. AppArmor limits the paths Ganesha can access. The non-root manager can activate exports through a private, method-restricted D-Bus socket. |
| Web Gateway | Config, transport identity and trust, token verification certificate, packaged frontend assets, and a dedicated log file | Uses the private HTTP bridge for Nginx and the operational bridge for NATS. Runs as its mapped service account with the LiteNAS group so it can read the verification certificate. Only its application log is writable. |
| Resources Monitor | Config, rule directory, transport identity and trust, and a dedicated log file | Uses the operational bridge for NATS subscriptions and service-token requests. Runs as its mapped service account with the LiteNAS group for rule and configuration access. Only its application log is writable. |
| System Metrics | Config, transport identity/trust, host `/proc` mounted at `/mnt/host/proc`, dedicated container log directory; monitoring bridge | Reads host CPU/memory data via `host_prefix`, without a host `/dev` mount or extra capabilities. |
| Journal Manager | Config, transport trust and service identity, auth verification certificate, host machine ID, generated passwd mapping, persistent and runtime journal trees, journald control directory, dedicated log file | Runs as the host journal account with only the LiteNAS configuration and systemd journal supplementary groups. Uses the host user namespace to preserve journal ACLs and reaches NATS on the operational bridge. Query confinement permits read access only. The already authorized vacuum request can invoke a separate sudo AppArmor profile with SETUID and SETGID and journal write access, including the host journald rotation socket. Both journal mounts are writable for vacuum and the container root stays read-only. |
| Process Metrics | Config, transport identity/trust, host `/proc` mounted read-only at `/mnt/host/proc`, host `/etc/passwd` read-only, dedicated container log file; monitoring bridge | Collects host process metadata through `host_prefix`; its numeric host identity and `lite-nas` supplementary GID preserve procfs and config access. It receives no extra capabilities, host PID namespace, or host devices. |
| Network Metrics | Config, transport identity/trust, host PID 1's `net` directory, `/proc/softirqs`, and `/sys` mounted read-only under `/mnt/host`; dedicated container log file; monitoring bridge | Reads host network counters via `host_prefix`. The counters follow host PID 1's network namespace through the procfs mount. |
| Disk Metrics | Config, transport identity/trust, host `/` mounted read-only at `/mnt/host` with `rslave` propagation, dedicated container log file; monitoring bridge | Reads host disk statistics, sysfs block topology, device symlink metadata, and filesystem usage. It uses host PID 1's mount table and calls `statfs` beneath `host_prefix`; visibility of host-mounted filesystems is intentionally broad. AppArmor denies writes under `/mnt/host`. |
| Sensor Monitor | Config, sensor-name mappings, transport identity/trust, host `/` mounted read-only at `/mnt/host` with `rslave` propagation, dedicated container log file; optional `/dev/vcio` and `/dev/vcio_gencmd` devices plus host `video` GID; monitoring bridge | Reads host sysfs and firmware model data. AppArmor denies writes under `/mnt/host`. The image includes `vcgencmd` on ARM64 only; the host launcher passes only device nodes that exist and the corresponding numeric GID. |
| Log Analysis | Config/rule drop-ins, service transport/auth identities, and an individual log file | Uses the security bridge for NATS and the dedicated logging bridge for rsyslog. |
| Network Security | Config, transport and identity certificates, individual log file; security bridge and host user namespace | Runs as the mapped non-root host identity with only the required `lite-nas` supplementary GID. Firewall observations arrive through authorized NATS subscriptions on the security bridge. Config and certificates are read-only; only its own log file is writable. |
| Mount Monitor | Config, transport and auth identities, read-only host `/proc/1/mountinfo` at `/mnt/host/mountinfo`, and `mount-monitor.log`; security bridge and host user namespace | Reopens the host mount table on each poll so mount IDs and paths reflect the host. Docker drops all capabilities. |
| Service Metrics | Config, transport identity, read-only host unit directories and /sys/fs/cgroup/system.slice, service-metrics.log; operational bridge and host user, PID, and cgroup namespaces | Reads unit metadata directly. Host PID and cgroup namespaces preserve host PID values and cgroup paths. The shared PID namespace exposes host process IDs. AppArmor limits filesystem access and Docker drops all capabilities. |
| Session Manager | Config, transport identity, token verification certificate, read-only host systemd boot marker, host system D-Bus socket, session-manager.log; security bridge and host user namespace | Runs image-local loginctl as its mapped non-root account. Polkit grants logind's shared session management and lock actions. AppArmor limits outgoing logind calls to inventory, properties, and individual session lock, unlock, and termination. Docker drops all capabilities. |
| System Service Monitor | Config, transport/auth identities, host `/run/systemd/system` read-only, `/run/dbus/system_bus_socket`, `system-service-monitor.log`; security bridge and host user namespace | Runs as its mapped non-root host identity with only the `lite-nas` and `lite-nas-operator` supplementary groups. Reads systemd unit state over D-Bus; does not receive the private systemd control socket or sudo. |
| Service Watchdog | Config, transport/auth identities, host `/etc/passwd` and `/etc/group`, `/run/systemd/system` read-only, `/run/dbus/system_bus_socket`, `service-watchdog.log`; security bridge and host user namespace; `SETUID` and `SETGID` | `setpriv` drops to the mapped non-root service account and its `lite-nas` and `lite-nas-security` groups. Host Polkit permits `systemctl start` and `stop` for any syntactically valid `.service` unit; Watchdog's config limits its normal recovery targets. A compromised Watchdog identity could start or stop other services. |
| Services Manager | Config, transport identity, token-signing certificate, host `/etc/passwd` and `/etc/group`, `/run/systemd/system` read-only, `/run/dbus/system_bus_socket`, Watchdog policy directory read/write, `services-manager.log`; host network and user namespace; `SETUID` and `SETGID` | Authenticated administrator RPCs run as the mapped non-root service account. Host Polkit permits start/stop/restart and grants the broader systemd `manage-unit-files` action to this account, with the related unit-management and daemon-reload implications. The dedicated account's broad systemd capability is a documented compromise-impact tradeoff. |
| Integrity / AIDE | Host `/` read-only at `/mnt/host` with `rslave`; host `/etc/machine-id`, `/etc/dpkg`, and `/etc/aide` read-only; host `/var/lib/dpkg` read-only; `/var/lib/aide` writable; service config, credentials, and `lite-nas-integrity.log`; host network and UTS namespaces; `CAP_DAC_READ_SEARCH` | AIDE configuration fragments are host-owned executable inputs whose helper commands and system metadata vary by installation. The container profile therefore grants recursive read access to `/mnt/host`, `/etc`, and `/var/lib/dpkg`, plus AIDE database writes, and allows standard system command trees to execute under the same confined profile rather than maintaining a per-command allowlist. The host machine ID, package database, and UTS namespace make fragment output reflect the host instead of the container. `host_prefix` defaults to `/mnt/host` and is passed as AIDE's `root_prefix`; the bind target and configured prefix must remain aligned. `setpriv` maps the process to the dedicated host service UID/GID and required groups. AIDE's database remains host state; the host package is retained and its standalone timer is disabled. |
| USB Manager | Service config, transport identity, token verification certificate, application log, and its own host command socket | The manager joins the security bridge. A socket-activated host helper invokes USBGuard for inventory and temporary or permanent allow/block decisions for numeric device IDs. The host helper uses the USBGuard abstract socket and libqb shared memory. |

Unit mounts are listed above; exceptional writable resources and host
privileges must also be documented beside their `ExecStart` declarations.
Docker Manager and ZFS Manager requirements record their exceptions.

Antivirus is a constrained startup exception: Docker starts `/usr/bin/setpriv`
as root with only `CAP_DAC_READ_SEARCH`, `SETUID`, and `SETGID`. `setpriv`
drops to the host-mapped Antivirus UID/GID, sets only the configured
supplementary groups, and retains only ambient `CAP_DAC_READ_SEARCH` for
protected host-path resolution and reads. The application itself is not run as
root, and the capability cannot write through DAC-protected paths. The
container root filesystem is read-only and AppArmor restricts host access.
Do not set Docker's `no-new-privileges` option for this service: its fixed
sudoers rules must elevate only the scanner and updater-control commands.

Integrity and USB Manager also use `/usr/bin/setpriv` as a short-lived root
entrypoint, then run their Go applications under the generated host UID/GID.
Integrity retains only `CAP_DAC_READ_SEARCH` so AIDE can read protected host
files and metadata; USB Manager retains only the UID/GID transition
capabilities. Its fixed image-local sudoers rules run the USBGuard client as
host root, while AppArmor limits its UNIX IPC and libqb shared-memory paths.
No host AIDE or USBGuard package is removed. Docker's `no-new-privileges`
option must remain unset inside these containers because their fixed
image-local sudoers rules invoke the required privileged tools.

RBAC also omits Docker's `no-new-privileges` option so its image-local setuid
`sudo` can perform the host-authorized `-n -ll -U` policy query. The host
sudoers rule permits that listing operation only; RBAC never executes the
queried command. The service confirms only exact absolute command-path entries
listed for root or all run-as users; wildcard, `ALL`, negated, digest, or
argument-bearing entries fail closed. AppArmor transitions `sudo` into a
separate profile that can read host identity and sudo policy files but cannot
read the host-root mount.
The container drops all capabilities except `SETUID`, `SETGID`, and
`AUDIT_WRITE`; only the sudo child profile permits their use. It also has a
read-only root filesystem and read-only host mounts. The systemd unit's
`NoNewPrivileges=yes` confines the Docker client; it does not set
no-new-privileges on the daemon-created container.

Service Watchdog and Services Manager use the same short-lived root
`setpriv` entrypoint and UID/GID transition capabilities, then execute their
Go applications as their dedicated host identities. Watchdog's bounded worker
uses the systemd CLI for recovery actions. Services Manager's background
worker runs allowed systemd CLI operations and manages its Watchdog policy;
there is no separate unit-file control socket helper.

## Host identity and access

The host owns service accounts, groups, and ACLs for host files, devices, and
sockets. A container adds process and filesystem isolation; it does not replace
host access control. Each ordinary service container has a named account in its
image and a dedicated host service account. Dockerfiles set `USER` to the
numeric, non-root image account, which provides a safe default for direct runs.
Its numeric ID is an image-local default, not a promise about the host's system
UID. When the host UID differs, the process runs under that numeric UID even
though the image's account record still uses its image-local ID. Software
requiring `getpwuid` for the runtime UID needs an explicit solution before it is
containerized.

Deployment resolves the host account's UID and primary GID and writes them to
the service environment file. The systemd Docker command uses
`--user=${SERVICE_UID}:${SERVICE_GID}`. For each additional host group needed to
access a mounted resource, deployment resolves its GID and systemd passes
`--group-add=${GROUP_GID}`. The primary group does not need `--group-add`.
Grant only the groups required by the container's mounted resources. Keep
ownership and ACL changes on the host, where they can be audited independently
of the image. Check both host permissions and container identity when access
fails.

The current service units use `--userns host` so daemon user namespace
remapping does not change the numeric UID/GID seen by host bind mounts. This
is an intentional reduction in user-namespace isolation to preserve host ACL
authority; AppArmor, dropped capabilities, read-only filesystems, and mount
limits remain in effect. Do not assume that equal usernames inside and outside
a container imply equal access. Deployment also repairs ownership and mode of
existing host log files before starting the services, since a file retained
from an older installation may have the wrong owner.

## Current service mapping

| Container | Host account | Runtime groups |
| --- | --- | --- |
| Moments API | `lite-nas-moments` | Primary `lite-nas-moments`; additional `lite-nas` |
| Moments media processor | `lite-nas-moments-processor` | Primary `lite-nas-moments-media-processor` |
| Moments captions | `lite-nas-moments-captions` | Primary group of the same name |
| Moments vectors | `lite-nas-moments-vectors` | Primary group of the same name |
| Moments translations | `lite-nas-moments-translate` | Primary group of the same name |
| Docker Manager | `lite-nas-docker-manager` | Primary `lite-nas-docker-manager`; additional `docker` and `lite-nas` |
| Nginx | `lite-nas-nginx` | Primary `lite-nas-nginx`; no supplementary groups. Certificate files receive a host ACL for that account. |
| NATS | Read-only NATS configuration, account policies, and serving certificates, plus its individual log file | One non-root container attaches to the NATS bridges and publishes TCP 4222 on host loopback. The server CA private key stays on the host. |
| Postfix | Host root | The Postfix master requires root to bind SMTP, create queue sockets, chroot workers, and change worker identities; AppArmor, read-only root filesystem, a restricted capability set, and explicit writable mounts constrain it. |
| Antivirus | `lite-nas-antivirus` | Mapped non-root host identity; its account stays locked on the host, with an image-local PAM account exception and exact-command sudoers rules for ClamAV scans and updater control |
| Antivirus signature updater | `clamav` | Mapped host ClamAV identity; writes only the host signature database |
| Auth Service | `lite-nas-auth-service` | Numeric non-root image default; runtime explicitly uses host root for PAM and shadow access |
| RBAC Service | `lite-nas-rbac` | Primary service group; additional `lite-nas`, `lite-nas-fs-rd`, and `lite-nas-rbac-service` for configuration, read-only host ACL traversal, and transport identity |
| File Service | `lite-nas-file-service` | Primary service group; additional `lite-nas` and `lite-nas-fs-rd`; the writer helper changes to the RBAC-verified non-root account |
| Stream Service | `lite-nas-stream-service` | Primary service group; additional `lite-nas` and `lite-nas-fs-rd` for read-only storage traversal |
| Users Manager | `lite-nas-users-manager` | Numeric non-root image default; runtime explicitly uses host root for PAM and account file updates |
| System email notifier | `lite-nas-sys-email-notifier` | Primary service group; additional `lite-nas` and `lite-nas-operator` |
| Security email notifier | `lite-nas-sec-email-notifier` | Primary service group; additional `lite-nas` and `lite-nas-security` |
| Mount Monitor | `lite-nas-mount-monitor` | Primary service group and supplementary `lite-nas` |
| Service Metrics | lite-nas-service-metrics | Primary service group and supplementary lite-nas |
| Session Manager | lite-nas-session-manager | Primary service group and supplementary lite-nas |
| System Service Monitor | `lite-nas-system-service-monitor` | Primary service group; additional `lite-nas` and `lite-nas-operator` |
| Service Watchdog | `lite-nas-service-watchdog` | Primary service group; additional `lite-nas` and `lite-nas-security`; host Polkit allows starting or stopping any valid `.service` unit, while Watchdog config limits normal recovery targets |
| Services Manager | `lite-nas-services-manager` | Primary service group; additional `lite-nas`; host Polkit permits start/stop/restart and grants the broad `manage-unit-files` action; its account owns the writable Watchdog policy directory |
| System logging manager | `lite-nas-sys-log-mgr` | Primary service group; additional `lite-nas` and `lite-nas-operator` |
| Security logging manager | `lite-nas-sec-log-mgr` | Primary service group; additional `lite-nas` and `lite-nas-security` |
| System Metrics | `lite-nas-system-metrics` | Primary service group; additional `lite-nas` |
| Process Metrics | `lite-nas-process-metrics` | Primary service group; additional `lite-nas` and `lite-nas-operator` on the host; only `lite-nas` is passed to the container |
| Network Metrics | `lite-nas-network-metrics` | Primary service group; additional `lite-nas` |
| Disk Metrics | `lite-nas-disk-metrics` | Primary service group; additional `lite-nas` |
| Sensor Monitor | `lite-nas-sensor-monitor` | Primary service group; additional `lite-nas`; `video` is passed as a supplementary container GID only when a Pi device node is present |
| Log Analysis | `lite-nas-log-analysis` | Primary service group and supplementary `lite-nas` group, with read ACL on the auth-identity root CA |
| Integrity | `lite-nas-integrity` | Primary service group; additional `lite-nas` and `lite-nas-security` |
| USB Manager | `lite-nas-usb-manager` | Primary service group; additional `lite-nas` |

The systemd units launch the Docker CLI as root so it can reach the host daemon.
For direct-running services, the `--user` option determines the service
process identity inside the container. Watchdog and Services Manager instead
start `/usr/bin/setpriv` as container root with only `SETUID` and `SETGID`,
then drop to the generated host UID/GID and required groups before executing
the application. Their systemd calls run as those mapped users through the
public system bus; Services Manager writes the dedicated Watchdog policy
directory as its mapped identity, and Watchdog reads it through the shared
`lite-nas` group.
Setting systemd `User=` to the service name would instead change the Docker
client's identity. It would require giving that host account Docker
socket access, which grants broad control over the host. `%U` in a system unit
is the UID of the systemd manager, normally `0`, and does not refer to
`User=`. Deployment therefore resolves the host IDs and writes them to the
unit's environment file. Docker Manager's `docker` group is a deliberate
exception because managing the Docker daemon is its purpose.

ZFS Manager has a numeric, non-root image default but its systemd unit explicitly
uses `--user=0:0` because it enters the host mount namespace and root, then
executes host `zfs` and `zpool` programs. Its service account on the host owns
its configuration, but that account is not yet the runtime identity. Changing
this requires a tested privilege design for `nsenter`, ZFS device access, and
host namespace operations; simply adding the host service UID would break
those operations.

Users Manager also has a numeric, non-root image default and a dedicated host
service account for configuration and transport identity. Its unit explicitly
uses `--user=0:0` with `--userns host` because host PAM, `useradd`, `usermod`,
and `userdel` must update host account files and create owned home directories.
It mounts host `/etc` and `/home` writable; the AppArmor profile limits file
access to PAM policy and account database paths, and the container drops all
capabilities except account file and ownership operations. This is a strong
host privilege exception: compromise of the service can affect host identities
within the profile's permitted paths. The service never invokes a shell and
validates account and group operands before calling fixed image commands.
Host PAM stack changes must be reviewed against the image's installed PAM
modules because the container uses host policy files with image libraries.
The `users-manager` backup target covers configuration and transport identity;
account database and home directory backups require the host's system backup
policy and should be restored with account services stopped.

Auth Service uses the same root and host user namespace exception for host PAM
authentication and its existing password change RPC. Its dedicated AppArmor
profile permits PAM/account files, signing and transport keys, state, and its
log. PAM's `unix_chkpwd` helper requires an AppArmor profile transition, so
both PAM containers omit Docker's `no-new-privileges` flag. Auth Service owns
login, token issuance, and session revocation. Users
Manager owns listing, creating, changing, and removing host accounts. Users
Manager asks Auth Service to verify access and revoke sessions before identity
changes; it does not authenticate credentials or issue tokens. Both services
import `shared/go/pamauth` for PAM calls, so password quality and history use
the mounted host PAM policy. Host PAM module changes must be reflected in both
images.

Moments model installation also uses a temporary root container to place model
files, then assigns host ownership and permissions before the service starts.
For SmolVLM and OPUS, the installer drops all capabilities, uses a read-only root
filesystem, and mounts only the respective model directory writable. The
long-running model containers use their dedicated service UIDs.

The Journal Manager image selects classic sudo for its image-local policy and
calls the validated vacuum entrypoint after the RPC role check. The host
daily journal vacuum timer keeps applying across the host. Regenerate
`journal-manager.env` and `journal-manager.passwd` through deployment after
a cross-host restore so runtime IDs match the new host ACLs.

Mount Monitor and Session Manager use the security bridge. Service Metrics
uses the operational bridge. All three use the host user namespace for
numeric host ACLs. Their only writable bind mounts
are individual application logs. Deployment refreshes the generated AIDE image
rules and installs Log Analysis rules covered by the Log Analysis directory
backup. Run deployment after cross-host restores to regenerate their
identity environment files before restarting the services.

## Automation services

Security Automation and Operational Safety Automation use the dedicated host
accounts `lite-nas-security-automation` and `lite-nas-ops-automation`. The
deployment scripts generate their `/etc/lite-nas/*.env` files from the host
UID, primary GID, and the `lite-nas` GID used to read configuration and rules.
Security Automation uses `lite-nas-security` and reads the physical host
interfaces through read-only sysfs mounts. Operational Safety Automation uses
`lite-nas-operational`. Both retain their mounted host effect sockets. Both use
`--userns host` to preserve bind-mount and socket permissions and have a
read-only root filesystem, no capabilities, and no new privileges.

| Service | Read-only mounts | Writable mounts |
| --- | --- | --- |
| Security Automation | Service configuration and rules, its NATS and service identity credentials and trust roots, token verification certificate, and its own effect socket directory | The incident journal under `/var/lib/lite-nas/security-automation` and the individual host application log |
| Operational Safety Automation | Service configuration and rules, its NATS and service identity credentials and trust roots, token verification certificate, and its own effect socket directory | The event ID store under `/var/lib/lite-nas/operational-safety-automation/event-ids` and the individual host application log |

The Docker launcher and host effect helpers have separate systemd confinement.
Each root-owned socket admits connections from its dedicated service group.
The socket-activated UFW helper retains NET_ADMIN and NET_RAW to apply and
verify the two existing narrowly scoped UFW rule forms. The CPU helper runs as
host root with an empty capability set because sysfs CPU policy attributes are
root-owned. It runs the existing bounded `cpupower` operation and reads policy
limits back. Each helper has a separate AppArmor profile, validates its typed
operands, and serializes host changes through verification and rollback.

Local deployment uses `scripts/deploy-security-automation.sh` and
`scripts/deploy-operational-safety-automation.sh`. The Debian package supplies
the images and the host helper executables. The shared image install function
refreshes AIDE's immutable image rules after each image build or load. File
logs use host logrotate and Log Analysis forwarding, while launcher and
helper diagnostics are available through the host journal.

Backup specifications include the rule and config files, identities,
generated environment files, systemd units, AppArmor profiles, and Log
Analysis drop-ins. Let active CPU tasks reach their normal limits before
stopping Operational Safety Automation for a restore. Its recipe leaves
service startup to the operator because CPU tasks are held in memory.

For a cross-host restore, stop both automation units. Clear `restart_units`
in the target Security Automation recipe and restart Backup and Restore to
load that recipe before restoring files. Regenerate both identity files
with the service deployment scripts and `--no-start`. Restore the original
restart setting and reload Backup and Restore after the cross-host restore
is complete. Verify the target UFW interfaces and enrolled CPU limits before
starting the automation units.

## Network Manager and Firewall Manager

The two management images use dedicated non-root host identities and 16 MiB
Docker memory limits. The read-only mounts carry the service INI, transport
credentials and trust, token-signing trust, and the directory containing the
service command socket. Each service mounts only its own application log
writable. The containers use host networking for local NATS and host user
namespaces for the Unix socket and file ownership mappings. Both drop all
capabilities.

The socket-activated host executors share the network management binary.
The route executor has only `CAP_NET_ADMIN`. The firewall executor has
`CAP_NET_ADMIN` and `CAP_NET_RAW` and uses UID 0 as required by UFW. Their
AppArmor profiles grant the fixed host commands access to their own state.
The standard Docker AIDE refresh includes both images.

## Adding another Dockerized service

Use these steps when moving a service into an image or adding a new one:

1. Build from the internal LiteNAS base at Stage 0, adding optional
   intermediate stages only for reusable components. Make the final stage the
   deployable service image, whether it contains a support daemon or a LiteNAS
   application with its runtime dependencies. Give it a numeric, non-root
   `USER` resolving to an image account and an exec-form `ENTRYPOINT` that runs
   the foreground application.
   Use a startup script only for required preparation, and end it with `exec`.
   Document any base-image or root-runtime exception. Do not mount host
   `/etc/passwd` or `/etc/group` unless the service needs host identity
   resolution (as Log Analysis does for rsyslog senders); such mounts must be
   read-only and narrowly allowed by AppArmor.
2. Run each service as its dedicated host account's numeric UID and primary
   GID, with only required supplementary groups. Deployment must generate an
   environment file from the actual host account IDs, and the systemd unit must
   reference it and pass those values to Docker. Include the environment file
   in backup/restore specifications; regenerate host-specific IDs after a
   cross-host restore before starting the service. Use `--userns host` only
   when host ACLs require matching numeric IDs, and document the isolation
   tradeoff. Drop all capabilities by default, add only required capabilities,
   and use `--read-only`, `no-new-privileges`, and narrowly scoped mounts where
   compatible. Any root, capability, or other least-privilege exception must
   state its concrete requirement and compensating confinement.
3. Mount only required host configuration, credentials, state, devices, and
   sockets. Make configuration and credentials read-only. For each writable
   path, state why it is needed in the unit comment, the service requirement,
   and the mount inventory above. Give the service its own container AppArmor
   profile with rules for those paths and privileges.
4. For LiteNAS application file logs, create an individual host file at
   `/var/log/lite-nas/<service>.log`, validate it is a regular file, and repair
   its runtime UID/GID and mode on deployment. Mount it at
   `/var/log/<service>.log`, allow only required log paths in AppArmor, and
   keep stdout/stderr attached to the unit journal. Confirm every file path is
   covered by host logrotate's daily, seven-day retention rule; add a rule if
   needed. Record handled failures in the application logger
   without request bodies or credentials. Add each file to the Log Analysis
   rsyslog `imfile` inputs, exact container-name forwarding condition, and
   rsyslog AppArmor read allowlist. Grant `syslog` read ACL after repairing
   directory and file access. Define container-specific security audit events
   in a dedicated Log Analysis rules drop-in for every containerized
   application, with the corresponding source/forwarding configuration needed
   to ingest those events. Keep rules focused on security-relevant events;
   ordinary service errors are not automatically security incidents.
   File Service deployment grants the host `admin` and `sudo` groups read
   access to existing active application logs in `/var/log/lite-nas` and
   listing access to the directory. The shared deployment helper grants
   the same ACLs to active files it creates. The daily copytruncate policy
   preserves ACLs on active files.
5. Verify the shared host journald 50 MiB limits and daily journal-vacuum
   service/timer are installed and enabled; these apply to the host journal,
   not as separate quotas for each container. Keep the journald config and
   vacuum service/timer in backup/restore coverage, along with the applicable
   logrotate config. Do not add a per-container journal-vacuum job.
6. Build and install the image through the repository's local build/deploy
   flow and package flow. Install the systemd unit and AppArmor profile. If an
   old host executable or profile exists, stop its unit, unload and remove its
   obsolete profile, and replace its backup selection with the container
   profile. Ensure the container's identity environment file and Log Analysis
   security-rule drop-in are covered by backup/restore specifications.
   Regenerate host-specific IDs before starting after a cross-host restore.
7. Keep Docker flags before the image and application arguments after it in a
   readable multiline `ExecStart=`. Verify that the image's `ENTRYPOINT`,
   mounted config, and arguments select the intended application. Check shell
   syntax and ShellCheck for deploy scripts, parse the AppArmor profile,
   inspect the effective unit arguments, and exercise the container on a
   Docker host before release.

## Optional PostgreSQL

See [PostgreSQL 18](postgresql.md) for deployment, mount and privilege details,
and the ZFS backup and restore procedure.

## Network access paths

LiteNAS uses separate Docker bridges for internal messaging and optional remote
ingress. The bridges reduce the attack surface by limiting which listeners a
container can reach. Network reachability, broker permissions, and application
authorization each apply independently. Containers share the host kernel, so
AppArmor, runtime capabilities, and filesystem permissions still matter.

### Docker topology

Docker Manager's topology draws every container returned by Docker, actual bridge
attachments, and reported host interfaces when opened or refreshed. Connections
on the same network share a color; selecting a node emphasizes its connections.
Colors can change when the set of connected networks changes. Containers using
host networking attach directly to the host. A container in Docker's `none`
namespace is shown without a network link. Docker Manager's network cleanup
preserves bridges labeled `org.lite-nas.origin=lite-nas`, including newly
staged tunnel bridges.

The following table describes intended and current service wiring rather than
the live inventory shown in Docker Manager.

| Connection | Intended topology | Current service wiring |
| --- | --- | --- |
| Messaging | One NATS container on the operational, security, monitoring, authentication, Moments, CLI, and AI bridges | The deployment attaches NATS to seven internal bridges and publishes no host port |
| Cloudflare and Tailscale | Dedicated ingress bridge per tunnel | Both bridges connect directly to Nginx. The host accepts only SSH from Tailscale. Tailscale file traffic uses the separate share bridge. |
| Log Analysis | Security NATS bridge and a dedicated rsyslog bridge | Host rsyslog connects over `lite-nas-logs` to the container's private TCP listener. |
| HTTP apps | Private reverse-proxy bridge and separate host ingress | Nginx uses `lite-nas-http` for Web Gateway, Moments, File Service, and Stream Service. The four apps use `lite-nas-operational` for NATS. Only the host relay can reach Nginx through `lite-nas-host`. |
| Samba and NFS | Operational bridge for manager RPCs and `lite-nas-share` for file traffic | Host addresses publish TCP 445 and 2049. Tailscale forwards directly over the share bridge. |
| Models | Moments processing workers use a dedicated bridge. | Media Processor, Captions, Vectors, and Translate reach NATS over `lite-nas-moments`. The Moments API uses the bridge-specific `lite-nas-nats-moments` alias for model traffic. The isolated AI bridge is reserved. |
| Email | Both notifiers submit mail through a private SMTP bridge. | The system notifier uses the operational NATS bridge and the security notifier uses the security NATS bridge. Both use `lite-nas-smtp` to reach a relay to Postfix's loopback listener. |
| Monitoring | Dedicated NATS bridge and read access to selected host resources | System, ZFS, Disk, Network and Process Metrics and Sensor Monitor use the monitoring bridge and their existing host mounts and devices |

The private HTTP bridge serves application backends. Nginx remains the public
HTTP(S) entry point for LAN and tunnel clients. The static app bundles are
served by Nginx and do not need individual bridge endpoints.

The email notifiers use `lite-nas-smtp` for submission. Postfix still sends
outbound mail from the host network. Moments uses a separate bridge and a host
relay for HTTPS geocoding. The default `docker0` bridge remains available to
internal Docker pipelines, and LiteNAS uses `lite-nas-host` for Nginx ingress.

The shipped tunnel nftables policies apply to tunnel traffic at startup.
Tailscale also loads default-deny input, forwarding, and output rules from
its image. Cloudflared runs without network administration capabilities and
its dedicated bridge is filtered on the host.

The target is default-deny ingress and egress for each workload, with
exceptions scoped to the required interfaces, peers or subnets, protocols,
and ports. For isolated containers, the policy belongs in their network
namespace or in host-owned rules for the container's bridge. Host-networked
containers share the host network namespace. A rules file in their image
does not provide an independent firewall. A host-networked service needs
host enforcement tied to the workload or migration to an isolated namespace
before it can have independent nftables rules. The general rollout is pending.

### Standalone topology viewer

Run `npm run dev --workspace lite-nas-network-topology` from the repository
root, open the Vite URL, and choose **Open JSON snapshot**. The browser reads
the file locally. Use the zoom controls to scale the diagram; PNG and SVG
exports retain the full diagram at its original dimensions. The viewer can be built with
`npm run build --workspace lite-nas-network-topology` for static hosting from
`.build/network-topology`.

The snapshot requires `containers` and `networks`. Include bridges in
`networks` with `"driver": "bridge"`. Use the link's `network_id` where
available or supply its network name alone. Optional `host_interfaces` list
interface names, addresses, and Linux bridge masters. The viewer also accepts
an optional `host_name`.

```json
{
  "host_name": "LiteNAS",
  "containers": [
    {
      "id": "web",
      "names": ["web"],
      "networks": [
        {"network_id": "frontend", "name": "frontend", "ipv4": "172.20.0.2"}
      ]
    }
  ],
  "networks": [
    {"id": "frontend", "name": "frontend", "driver": "bridge", "subnets": ["172.20.0.0/16"]}
  ]
}
```

React apps can import `NetworkTopology` and `topologySnapshotSchema` from
`@lite-nas/network-topology`. Parse untrusted JSON with the schema and render
`<NetworkTopology title="Network topology" snapshot={snapshot} />` inside the
app's LiteNAS language and MUI theme providers. The app supplies and refreshes
the snapshot. To use explicit positions, pass a `TopologyGraph` as `graph`.

### Docker network backup and restore

The `docker-runtime` backup recipe saves the network creation files in
`/etc/lite-nas/docker-networks/` along with Docker and containerd settings.
The files define the LiteNAS-managed NATS, Cloudflare Tunnel, and Tailscale
bridges. Startup recreates missing bridges from those files and checks
existing bridges against the expected topology. The tunnel backup recipes
hold the host interface, Tailscale host address, and tunnel identity.

Restore the Docker runtime configuration before starting the managed
services on a replacement host. Docker engine network databases and
operator-created networks are outside this recipe. The tunnel nftables
policies ship separately in the LiteNAS bundle and the Tailscale image.

### Internal NATS bridges

| Docker bridge | Client endpoint | NATS account |
| --- | --- | --- |
| `lite-nas-operational` | `tls://lite-nas-nats-operational:4222` | HOST for existing manager certificates, OPERATIONAL for role certificates |
| `lite-nas-security` | `tls://lite-nas-nats-security:4222` | Security service identities and subject permissions |
| `lite-nas-ai` | `tls://lite-nas-nats-ai:4222` | Reserved, with publishing and subscribing denied |
| `lite-nas-monitoring` | `tls://lite-nas-nats:4222` | Existing collector identities and their subject permissions in the HOST account |
| `lite-nas-auth` | `tls://lite-nas-nats:4222` | Existing Auth and RBAC identities and their subject permissions in the HOST account |
| `lite-nas-moments` | `tls://lite-nas-nats:4222` | Existing Moments processor and model worker identities in the HOST account |
| `lite-nas-cli` | `tls://lite-nas-nats:4222` through `/run/lite-nas-cli-nats/broker.sock` | Existing CLI identities and subject permissions in the HOST account |

`nats-server.service` starts one container and one NATS process. Its seven
bridges use Docker's internal isolated mode and separate Docker IPAM subnets.
The bridge policy allows new container connections only to the local NATS
endpoint on TCP 4222 and permits the replies. The deployment keeps NATS
off the host's listening ports. IP forwarding inside the container is
disabled. Engine 28 or newer is required for isolated bridge mode.
[Docker port publishing and gateway modes](https://docs.docker.com/engine/network/port-publishing/)

Mutual TLS maps each client to one NATS account. Each account owns its subject
namespace, and the role accounts have no message exports to one another.
Certificate account mapping is independent of the client's source subnet.
The shared server certificate covers all bridge DNS names. Existing clients
configured for `127.0.0.1:4222` lose
broker access with this topology until they migrate to a supported endpoint.
With `--no-nats-config`, the custom broker must listen on its container
interfaces to serve bridge clients.

To issue or rotate a bridge client certificate, select the role and an
authorized service user. The example grants the operational identity to the
network manager:

```bash
sudo /usr/libexec/lite-nas/scripts/rotate-nats-certificates.sh \
  --role operational --user lite-nas-network-manager
```

Mount the client's `client.crt` and `client.key` from
`/etc/lite-nas/certificates/nats-roles/<role>/<user>/` and the trust root
from `/etc/lite-nas/certificates/transport/root-ca.crt` into that client.
Each role key directory is restricted to that service's Unix group.
Attach the client to its role bridge and configure the corresponding DNS
endpoint. Existing bridge clients require the role certificate to enter
their role account. The deployment disables and removes the old broker unit
template. Both the local and Debian deployment paths use the same migration.

Docker Manager, Services Manager, Network Manager, Firewall Manager, ZFS
Manager, Journal Manager, and System Logging Manager use
the operational bridge with their existing NATS certificates. Those
certificates keep them in the HOST account, where their current RPC
permissions and consumers are defined. Samba and NFS managers reach NATS
directly on the operational bridge. The bridge firewall blocks file ports on
the operational endpoints. Docker publishes their configured host addresses and Tailscale
forwards to the share addresses while preserving tailnet client IPs.

USB Manager, Users Manager, Session Manager, Antivirus, LiteNAS Integrity,
Security Logging Manager, Security Email Notifier, Log Analysis, Network
Security, and Security Automation use the security bridge with their existing NATS identities
and subject permissions in the HOST account.

The email notifiers join `lite-nas-smtp` alongside their respective NATS
bridges. The SMTP relay listens at `172.30.79.1:25` on `br-ln-smtp` and
accepts only the two notifier addresses. It forwards to Postfix at
`127.0.0.1:25`, preserving local delivery and outbound mail routing.

Only Auth, RBAC, and NATS join the authentication bridge. Authorized clients
on other bridges continue requesting Auth and RBAC RPCs through NATS using
their existing subject permissions. The same firewall policy restricts the
monitoring, authentication, Moments, and CLI bridges to broker traffic. Mount
Monitor reports mount events on the security bridge for Antivirus. Backup and
Restore reaches NATS through a private Unix socket and relay on the security
bridge. Its host namespace allows UFW restore to apply to the host. System
Service Monitor and Service Watchdog also use the security bridge. Resources
Monitor and Service Metrics use the operational bridge.

The monitoring bridge firewall permits IPv4 address resolution and collector
connections to NATS on TCP port 4222. It blocks other IP traffic, including
connections between collectors. Each collector reads host data through its
existing mounts and devices.

Host CLI tools connect through a local Unix socket. The CLI relay joins
`lite-nas-cli` and forwards the TLS stream without terminating it. Each tool
still presents its own certificate to NATS. The socket supports the existing
CLI access groups without exposing a host TCP listener.

To verify a deployment, check that Docker shows all seven internal bridges
with no host port binding. A client on a role bridge should connect through
its own DNS alias and fail to reach the other role bridge IPs. A client with a role
certificate should receive messages published within its account and never
receive messages from another account on the same subject.

### User-facing ingress

The optional tunnels use direct bridge paths to Nginx. For LAN HTTPS and
loopback HTTP, a host TCP relay uses `lite-nas-host` and preserves client IPs
through PROXY protocol. LAN HTTPS passes through the host's inbound firewall. Nginx forwards application requests through
`lite-nas-http`. Moments also uses this bridge for File Service and has a
dedicated bridge to a host relay for its configured HTTPS geocoder. The
firewall blocks routing from the bridge. The relay fetches only the configured
HTTPS endpoint, with redirects disabled.

| Path | Entry point | Scope |
| --- | --- | --- |
| Direct LAN | Nginx over HTTPS on TCP 443 | Security Automation can deny a verified source on physical interfaces. |
| Cloudflare Tunnel | Nginx at `172.30.78.3:80` on `cloudflared-docker` | LiteNAS and Moments web origins. Host services are blocked. |
| Tailscale | HTTPS goes to Nginx at `172.30.77.3:443`. SMB and NFS use `lite-nas-share`. Only SSH reaches the host. | Tailnet policy controls access. Automated firewall denies are scoped to physical ingress interfaces. |
| Private PostgreSQL clients | A host address bound by PostgreSQL | Attach only database clients to their own Docker network. Configure its firewall and database access as described in [Private Docker clients](postgresql.md#private-docker-clients). |

The optional tunnel installers create their own bridges. The tunnel backup
recipes preserve service definitions alongside the local tunnel identity and
runtime settings.
The PostgreSQL installer preserves the existing listener and client
configuration. The operator configures its private client network and rules.

### External HTTP origins on the Cloudflared bridge

Deploy the origin independently on `cloudflared-docker` with a fixed IPv4 address
from `172.30.78.4` through `172.30.78.254` and a fixed unicast MAC address. Leave
its port unpublished. Keep the Nginx upstream configuration under your own
management and point it at the authorized IP and TCP port.

Create the root-owned `/etc/lite-nas/docker-networks/cloudflared-origins.conf`
with one IPv4 address, TCP port, and MAC address per line, separated by
whitespace. A `#` starts an optional description or comment. For example:

```text
172.30.78.4 8080 02:42:ac:1e:4e:04 # independently managed HTTP origin
```

Apply changes with `sudo systemctl --no-pager reload lite-nas-http-network.service`.
After an upgrade, restart `lite-nas-nginx.service` to recreate Nginx with its
fixed bridge MAC. If the optional tunnel is still running with the older host
policy, restart `cloudflared-docker.service` to load the updated policy.

An empty or absent file authorizes zero external origins. Remove the entry and
reload to revoke access, including for established connections. The bridge
uses the configured IP and MAC to identify each peer. Limit Docker control and
bridge attachment to trusted operators, and drop `NET_RAW` and `NET_ADMIN`
from external origin containers to prevent packet spoofing.

## Optional Cloudflare Tunnel and Tailscale

Deploy All and Debian installation stage both tunnel images and units and
create the `cloudflared-docker` and `tailscale-docker` bridges. Fresh
installations leave both units disabled and stopped. The bridges appear
in Docker inventory before the tunnels are configured. The tunnel units
install their host firewall rules and routes when started. Upgrades keep the
existing enablement and host configuration, and restart only running
LiteNAS-managed tunnels. The Debian installer automatically migrates the
standalone `local/tailscale-docker:latest` and `local/cloudflared-docker:latest`
units with matching network scripts. It reads the uplink from the standalone
firewall rules and checks the Tailscale host address against that interface.
Enabled standalone units start even if previously stopped. Disabled inactive
units stay stopped. Other external services retain their existing deployment.
Deploy All with `--no-start` leaves running tunnels alone.

To manually migrate standalone Docker units installed under `/etc/systemd/system`,
use a LAN or console session independent of both tunnels. Confirm the uplink
and LAN address first. Run each command separately and verify connectivity
before migrating the next tunnel.

```bash
sudo /usr/libexec/lite-nas/scripts/deploy/optional-container.sh --adopt cloudflared HOST_UPLINK
sudo /usr/libexec/lite-nas/scripts/deploy/optional-container.sh --adopt tailscale HOST_UPLINK HOST_IPV4
```

Migration requires the standalone network scripts under
`/var/lib/<service>-docker/scripts` and the existing token or node state.
It stages and probes the image before stopping the old service, saves the
units, AppArmor profile and identity in a private directory under
`/var/backups`, and restarts a previously active tunnel. A failed cutover
attempts to restore those files and the old service. For a stopped tunnel,
use `--adopt --start` to start it and check readiness during migration.
After a successful started migration, the old source tree is moved into that
private backup. Cloudflare cleanup removes only stopped
`cloudflared-legacy-*` containers using the legacy image and exact read-only
token bind mount; the token file and upstream image tag are retained. This leaves boot enablement
unchanged. Tailscale migration requires
`PORT=41641` and reuses `FLAGS` from `/etc/default/tailscaled` through
`/etc/lite-nas/tailscale-standalone.env`. Protect the backup as
a credential. Subsequent upgrades manage the migrated tunnels automatically.

The following commands configure each tunnel for its host. On a source
deployment, use `scripts/deploy/optional-container.sh` in place of the
packaged script.

| Service | Configure as root | Update as root |
| --- | --- | --- |
| Cloudflare Tunnel | `/usr/libexec/lite-nas/scripts/deploy/optional-container.sh cloudflared HOST_UPLINK` | `systemctl start cloudflared-update.service` |
| Tailscale | `/usr/libexec/lite-nas/scripts/deploy/optional-container.sh tailscale HOST_UPLINK HOST_IPV4` | `systemctl start tailscale-update.service` |

Use the host's outbound interface for `HOST_UPLINK`. For Tailscale,
`HOST_IPV4` is the LiteNAS address that serves SSH, HTTPS, SMB and NFS. Both
services use Docker, AppArmor, UFW and nftables. Tailscale also requires
`/dev/net/tun`. If a standalone or native deployment already owns the unit
or container name, retire it before installing and retain its credentials or
node state. Keep a separate management connection when switching over.

Cloudflare Tunnel uses a remotely managed tunnel token in
`/etc/cloudflared/token`. At startup LiteNAS grants the dedicated host
account read access to the token and mounts it read-only. Point the managed
tunnel's LiteNAS origin at `http://172.30.78.3:80` and keep the appropriate Host
header for the Moments virtual host. Update any remotely managed origin that
still points to `172.30.78.1:80` when deploying these changes. Cloudflare
reaches Nginx on the same bridge. The existing tunnel bridges disable Docker's
inter-container connectivity. LiteNAS uses narrowly scoped Docker
`DOCKER-USER` exceptions and nftables peer filters for the two web origins.
Cloudflared runs unprivileged with a read-only root filesystem and zero
capabilities. Its dedicated bridge permits the configured Cloudflare edge and
DNS destinations and the Nginx HTTP origin on TCP 80. The host drops SSH
and PostgreSQL on the tunnel bridge. SSH attempts on that bridge are
rate-limited in the kernel log and picked up by LiteNAS Log Analysis.

Tailscale uses `/var/lib/tailscale/tailscaled.state` for its node identity,
`/var/cache/lite-nas/tailscale` for its writable cache, and bounded tmpfs
mounts for its socket and temporary files. With no existing state, enroll it
after starting `tailscaled.service` using
`docker exec -it tailscaled tailscale up --accept-dns=false --snat-subnet-routes=false`
and turn off Tailscale's own updater with
`docker exec tailscaled tailscale set --auto-update=false`.
The daemon runs as root inside its Docker network namespace to configure the
TUN interface and its firewall. Docker grants `NET_ADMIN` and `NET_RAW` and
the single TUN device. Tailscale has a 128 MiB memory limit. AppArmor, a
read-only root filesystem and dedicated host and container firewall rules
limit access. Container output allows loopback, established replies, essential
IPv4 network errors, and the daemon transport on its Docker interface. The
bridge forwards TCP 22 to the configured host address and TCP 443 directly
to Nginx. SMB on TCP 445 and NFSv4 on TCP 2049 use the separate
`lite-nas-share` attachment. The host firewall restricts the daemon's outbound traffic to DNS,
TCP 80 and 443 for control and relay traffic, UDP 3478 for STUN, and direct
peer UDP from source port 41641. Both agents use the host user namespace to
match ownership of
their bind-mounted credentials or state.

The Debian build unconditionally creates and packages the PostgreSQL,
Cloudflare Tunnel, and Tailscale images, including when those optional services
are disabled. It uses `docker/postgresql/Dockerfile`,
`docker/cloudflared/Dockerfile`, and `docker/tailscale/Dockerfile` with the
shared LiteNAS base. Installation, upgrades and adoption load the versioned
archives and run the image probes locally; a missing archive fails deployment
without starting an online build. A package upgrade reloads the tunnel archive
even when its version tag already exists, so the installed implementation is
replaced while the existing tunnel identity and configuration remain mounted.
After a successful promotion, obsolete LiteNAS image tags are removed only
when no container references them. PostgreSQL's data and configuration
mounts are retained.

Each explicit updater service pulls a clean Ubuntu 26.04 base and starts a disposable installer
container. The Ubuntu base is used directly so the update works on packaged
hosts without a separately installed LiteNAS build base. The installer uses
the vendor's signed APT repository, and receives no live service mounts or
credentials. The updater commits the installed filesystem to a candidate
image, runs its version check and the Tailscale firewall probe where
applicable, and then selects the updated image. For a running tunnel the
updater recreates the container, checks Cloudflare readiness, and verifies
that an enrolled Tailscale node retains its prior tailnet IPv4 address.

For each service, the first install uses `:VERSION` and subsequent updates
use `:VERSION-updated`. `VERSION` is the LiteNAS Debian version formatted
as a Docker tag. For example, Debian version `0.65.0~beta.161.63f1167`
produces `lite-nas/tailscale:0.65.0-beta.161.63f1167` on first install
and `lite-nas/tailscale:0.65.0-beta.161.63f1167-updated` after an update.
The updater uses `:VERSION-candidate` temporarily and retains the previous
image as `:VERSION-rollback`. It restores the prior selection if activation
fails. The update units can also be run on demand. For an existing
installation with an unversioned image tag, rerun the optional installer
once to refresh its systemd unit.

Runtime logs go to the unit journal and to
`/var/log/lite-nas/{cloudflared-docker,tailscaled}.log` for rotation and
Log Analysis. Backup specifications cover the token or node identity,
runtime environment, AppArmor profile and Log Analysis rules. Stop the
service before restoring its state. Rerun its installer with the destination
host's interface and address after a cross-host restore to refresh account
IDs and the token ACL.

To start a configured tunnel and enable it at boot, run
`systemctl enable --now cloudflared-docker.service` or
`systemctl enable --now tailscaled.service`. Use `systemctl start` with the
same unit name to start it for the current boot only.

Deploy All with bootstrap enabled and Debian runtime installation install and
start `zfs-arc-limits.service` and `lite-nas-zram-manager.service`. Existing
settings in `/etc/lite-nas/zfs/arc.env` and `/etc/lite-nas/zram.env` are
preserved.

Run `systemctl disable --now cloudflared-docker.service` or
`systemctl disable --now tailscaled.service` to stop and disable one of the
optional agents. Nginx keeps its bridge attachments so the tunnel origins are
available when the agents start.
