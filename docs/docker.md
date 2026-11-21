# Dockerized Services

## Image contents and lifecycle

The application executable, scripts, and runtime dependencies belong in the
image. Host mounts provide only configuration, credentials, data, devices, and
sockets needed by the running service. Compatible service images extend the
hardened `lite-nas/lite-nas-base` image and add their own application files and
service account. A different base needs a documented reason and a build plan.
The host may temporarily produce a binary while assembling an image, but the
running container must execute the copy installed in the image.

The host AIDE policy hashes containerd image blobs. For classic `overlay2`,
deployment generates rules for the layer IDs in Docker's image layer database;
container writable layers are excluded. Image loads and builds refresh that
rule list, while acceptance of a changed AIDE baseline remains an operator
decision. This protects stored image bytes. It does not verify which image tag
a unit starts or independently hash containerd's unpacked snapshots; those
require a separate runtime image identity and filesystem check.

The units also use `--read-only` to prevent normal writes to the container
root filesystem. This does not make writable host mounts or Docker's storage
itself immutable. AIDE and rsyslog remain host services; no per-container AIDE
database or rsyslog daemon is needed. See [Security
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

Application logs configured for file output use individual writable bind
mounts under the host's `/var/log/lite-nas` directory. Deployment creates each
file with its runtime account ownership (root for Auth Service, Users Manager,
and ZFS Manager),
rejects non-regular files, and repairs ownership and mode on upgrades. AppArmor
permits only each service's file.
The host's `lite-nas` logrotate rule covers these files. Container stdout and
stderr remain attached to systemd and available in the host journal; journal
capture and application file logging serve different outputs. Each Python model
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
Manager images use Ubuntu 26.04. ZFS Manager's image has diagnostic ZFS tools,
while management calls execute the host tools. Docker Manager's base remains a
separate decision. The ZFS Debian package also currently includes a host copy
of the binary in addition to its prebuilt image; runtime executes the image
copy.

Moments and Docker Manager deployment resolve host IDs into root-owned service
environment files under `/etc/lite-nas`. Their backup targets include these
files, and the backup service's AppArmor profile permits restoring them. These
IDs are specific to the host: after restoring onto a different host, rerun the
service deployment to regenerate them before starting the containers. A restore
of the service backup target requests a unit restart, so stop the affected
units before a cross-host restore until that regeneration is complete.

The old host-executable Moments AppArmor profile is not packaged. During an
upgrade, Moments deployment stops the old unit, unloads that profile, removes
its file, and then uses the five corresponding container profiles. The AppArmor
backup target selects those container profiles.

## Mount and privilege inventory

| Service | Host resources | Purpose and privilege |
| --- | --- | --- |
| Docker Manager | `/var/run/docker.sock`, `docker-manager.log` | Calls the local Docker Engine. Socket access can control the host daemon; the service alone receives the `docker` GID and its AppArmor socket rule. Its application log is a single writable host file. |
| Auth Service | Host `/etc`, `/var/lib/faillock`, `/var/lib/lite-nas-auth`, read-only CrackLib dictionary, `auth-service.log`; host user namespace and root runtime | Authenticates through host PAM, issues tokens, and owns sessions. Its existing password change RPC uses host PAM; it never creates or removes accounts. Writable `/etc` permits PAM to replace shadow atomically. |
| ZFS Manager | `/dev/zfs`, host `/dev`, `/proc`, `/sys`; host PID and user namespaces; `SYS_ADMIN` and `SYS_CHROOT`; `zfs-manager.log` | Reaches the host ZFS module and enters the host mount namespace/root to execute host ZFS tools. This is intentional host-level privilege. Its application log is a single writable host file. |
| Users Manager | Host `/etc`, `/home`, `/var/lib/faillock`, read-only CrackLib dictionary, `users-manager.log`; host user namespace and root runtime | Creates and removes local host accounts and changes passwords through the host PAM policy. `/etc` must be a directory mount so account tools can atomically replace passwd, group, and shadow files. Root with narrow capabilities and AppArmor has direct host account authority; `/home` is writable to create account homes. This is intentional host-level privilege. |
| Moments API | Config, signing certificate, transport identity/trust, city data, SQLite state, `moments.log` | Reads configuration and trust material; writes only its state and single log-file mounts. |
| Moments media processor | Config, transport identity/trust, `moments-media-processor.log` | Fetches source media through File Service; no host media directory is mounted. Its application log is a single writable host file. |
| Moments model workers | Config, transport identity/trust, dedicated model directories, one log file per worker | Reads model weights and File Service data; the vector worker's model directories are mounted writable for managed model updates. Caption, vector, and translation errors go to their respective host log files; uncaught output remains in the journal. |

Each unit has comments beside `ExecStart` describing its exact mounts. Docker
Manager and ZFS Manager requirements record their exceptional host privileges.

## Host identity and access

The host owns service accounts, groups, and ACLs for host files, devices, and
sockets. A container adds process and filesystem isolation; it does not replace
host access control. Each ordinary service container has a named account in its
image and a dedicated host service account. Dockerfiles set `USER` to that
named, non-root account, which provides a safe default for direct image runs.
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
| Auth Service | `lite-nas-auth-service` | Named image default; runtime explicitly uses host root for PAM and shadow access |
| Users Manager | `lite-nas-users-manager` | Named image default; runtime explicitly uses host root for PAM and account file updates |

The systemd units launch the Docker CLI as root so it can reach the host daemon.
The `--user` option determines the service process identity inside the
container. Setting systemd `User=` to the service name would instead change
the Docker client's identity. It would require giving that host account Docker
socket access, which grants broad control over the host. `%U` in a system unit
is the UID of the systemd manager, normally `0`, and does not refer to
`User=`. Deployment therefore resolves the host IDs and writes them to the
unit's environment file. Docker Manager's `docker` group is a deliberate
exception because managing the Docker daemon is its purpose.

ZFS Manager has a named, non-root image default but its systemd unit explicitly
uses `--user=0:0` because it enters the host mount namespace and root, then
executes host `zfs` and `zpool` programs. Its service account on the host owns
its configuration, but that account is not yet the runtime identity. Changing
this requires a tested privilege design for `nsenter`, ZFS device access, and
host namespace operations; simply adding the host service UID would break
those operations.

Users Manager also has a named, non-root image default and a dedicated host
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
The long-running model containers use their dedicated service UIDs.

## Adding another Dockerized service

Use these steps when moving a service into an image or adding a new one:

1. Put its executable, scripts, and dependencies in a child of the shared
   LiteNAS base. Give the image a named, non-root `USER` and an exec-form
   `ENTRYPOINT` that runs the foreground application. Use a startup script
   only for required preparation, and end it with `exec`. Document any base
   image or root-runtime exception. Do not mount host `/etc/passwd` or
   `/etc/group` into the container; image names and host numeric IDs have
   different roles.
2. Create a dedicated host account and primary group in deployment. Resolve
   its UID/GID and only required supplementary group IDs into a root-owned
   environment file, then pass them with `--user` and `--group-add`. Use
   `--userns host` when host ACLs require the numeric IDs to match. Record
   any root override and its privilege reason.
3. Mount only required host configuration, credentials, state, devices, and
   sockets. Make configuration and credentials read-only. For each writable
   path, state why it is needed in the unit comment, the service requirement,
   and the mount inventory above. Give the service its own container AppArmor
   profile with rules for those paths and privileges.
4. Create a dedicated host application log file under `/var/log/lite-nas`,
   validate that it is a regular file, and repair its runtime UID/GID and mode
   on deployment. Mount that file writable, allow only that file in AppArmor,
   and keep stdout/stderr attached to the unit journal. Record handled
   failures in the application logger without request bodies or credentials.
   Add the file to the Log Analysis rsyslog `imfile` inputs, exact container-name
   forwarding condition, and rsyslog AppArmor read allowlist. Grant `syslog`
   read ACL after repairing file ownership and mode. Add matching source and
   rules in the Log Analysis drop-in directory for explicit security events.
5. Build and install the image through the repository's local build/deploy
   flow and package flow. Install the systemd unit and AppArmor profile. If an
   old host executable or profile exists, stop its unit, unload and remove its
   obsolete profile, and replace its backup selection with the container
   profile. Back up generated identity environment files; regenerate their
   host-specific IDs before starting after a cross-host restore.
6. Keep Docker flags before the image and application arguments after it in a
   readable multiline `ExecStart=`. Verify that the image's `ENTRYPOINT`,
   mounted config, and arguments select the intended application. Check shell
   syntax and ShellCheck for deploy scripts, parse the AppArmor profile,
   inspect the effective unit arguments, and exercise the container on a
   Docker host before release.
