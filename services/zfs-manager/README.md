# ZFS Manager

The standalone UI is served at `/apps/zfs-manager/` and embedded in the admin
panel under Storage → ZFS. The gateway exposes `/api/zfs/items`,
`/api/zfs/delete`, and `/api/zfs/set` to administrator-equivalent sessions.
The Go service checks the same live token over NATS before accepting work.

One bounded channel carries validation intents to the outbound messaging worker.
A second bounded channel carries validated operations to the single ZFS worker.
Each channel has capacity 32, applies request cancellation and backpressure, and
stays open until NATS callbacks have drained. Pending work receives cancellation
on shutdown.

The container binds host `/dev`, `/proc`, and `/sys` and enters the host mount
namespace and root for each fixed `zpool` or `zfs` command. It uses the host
executables to match the host kernel module and to resolve mountpoints on the
host. The image includes ZFS tools for diagnostic access, but management calls
always target the host. It does not mount arbitrary host directories into its
own root filesystem.

The image extends the LiteNAS Ubuntu 26.04 base and starts the image-installed
binary directly through an exec-form `ENTRYPOINT`. The systemd unit mounts the
service config, transport certificate and trust, and token-verification
certificate read-only. Its `/dev/zfs`, host
`/dev`, `/proc`, and `/sys` mounts, host PID/user namespaces, and `SYS_ADMIN`
and `SYS_CHROOT` capabilities deliberately grant host-level ZFS operations.
The unit runs the container as root for those operations; the image's non-root
default protects direct runs without that override.

Pool creation accepts explicit block device paths and one single disk, mirror,
or RAIDZ vdev and mounts the new pool under `/mnt/<pool>`. It does not force
reuse of a device with existing signatures.
Dataset, volume, and snapshot deletion is non-recursive and does not force
unmounts. Destroying a pool removes the pool and all of its data. Pool import/export,
snapshot rollback, encryption, and arbitrary ZFS properties are outside this
first version. Property changes are limited by the Go service's allowlist.

Use `scripts/deploy-zfs-manager.sh` for a local installation or the standard
`build-all.sh` and `deploy-all.sh` flows. The Debian package contains the UI,
Go binary, and a prebuilt container image; postinstall loads that image and
starts the systemd service. A live integration check requires a host with the
ZFS kernel module, `/dev/zfs`, Docker, AppArmor, and test block devices.
