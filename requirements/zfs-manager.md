# ZFS Manager Container Requirements

- `zfs-manager/IR-001`: Run the management service in one systemd-managed Docker
  container extending `lite-nas/lite-nas-base` (Ubuntu 26.04), with its
  application binary installed in the image and its
  configuration, transport trust and client identity, and token-verification
  certificate mounted read-only. Use a direct, exec-form Dockerfile `ENTRYPOINT`
  so the attached Docker client reports application output and exit status to
  systemd without a shell interpreter. Mount only its writable
  `/var/log/lite-nas/zfs-manager.log` host file for application logs.
- `zfs-manager/SR-001`: Grant the container only the host privileges needed to
  manage ZFS: `/dev/zfs`, host `/dev`, `/proc`, and `/sys` views, host PID and user
  namespaces, and `SYS_ADMIN` and `SYS_CHROOT` capabilities under its dedicated
  AppArmor profile. These mounts and capabilities allow the service to enter the
  host mount namespace and root and execute host `zfs` and `zpool` binaries; they
  are privileged host access, not ordinary container isolation. Keep the root
  runtime override explicit until a separately tested non-root design exists.
- `zfs-manager/SR-002`: Validate ZFS object names, properties, sizes, and device
  paths before invoking fixed host commands without a shell. Resolve explicit
  block devices under `/dev` and bound captured command output.
