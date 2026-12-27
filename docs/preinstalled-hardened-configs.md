# Preinstalled Hardened Configs

LiteNAS's single Debian package installs the service baseline and depends on
AIDE, ClamAV, USBGuard, rsyslog, AppArmor, UFW, and other runtime packages listed
in `packaging/debian/lite-nas/DEBIAN/control.in`. OpenSCAP is not a package
dependency; operators install and use it separately for compliance assessment.

## Service and Host Baseline

The package deploys dedicated service identities, systemd units, AppArmor
profiles, NATS permissions, and repository-managed configuration. Log Analysis
receives selected rsyslog records through a socket-activated Unix datagram
socket. Network Security evaluates UFW blocked TCP attempt events. The current
SIEM path and its limits are described in [Security
Monitoring](./security-monitoring.md).

## Host Firewall

Deployment sets UFW to deny incoming and routed traffic by default and allow
outgoing traffic. Explicit host rules allow services such as HTTPS on
`443/tcp`. UFW's built-in rules allow loopback. LiteNAS keeps the default
Docker bridge, `docker0`, for internal Docker pipelines and denies new
connections from it to host listeners. nftables also drops new host-originated
and forwarded connections into `docker0`, including Docker-published traffic.
Container peers and replies to outbound connections remain available.
Managed web ingress uses `lite-nas-host`.

Docker-published ports use a separate forwarding path and can bypass UFW's
host-input rules. See [Docker packet filtering and firewalls](https://docs.docker.com/engine/network/packet-filtering-firewalls/#docker-and-ufw).

## Docker Service Boundary

The shipped service images contain the application and its dependencies, and
their systemd units use a read-only container root filesystem. Explicit host
mounts still provide writable logs or state where required. AIDE and rsyslog
run on the host: AIDE checks covered stored image content, and rsyslog reads
each container's host application audit file for Log Analysis. Neither tool is
installed inside every image. Host disk encryption is a separate operator
decision; this package does not provision BitLocker or LUKS. See [Security
Hardening](./security-hardening.md) for the control boundary and its limits.

## Log Retention

The packaged `/etc/logrotate.d/lite-nas` policy rotates direct
`/var/log/lite-nas/*.log` files daily, retains seven rotations or seven days
of archives, compresses old files, and uses `copytruncate` for loggers that
keep their file open. Empty files rotate too, so archive age is checked daily.
The host enables `logrotate.timer`.

The host journald drop-in limits persistent and runtime journal storage to
50 MiB and rotates active journal files after one day. A LiteNAS timer runs
`journalctl --rotate --vacuum-size=50M` daily, including after missed runs.
The journal's age is not capped: its history lasts as long as the 50 MiB budget
allows. Operators should check available storage and retention needs.

## Integrity Monitoring

LiteNAS ships AIDE configuration drop-ins and runs LiteNAS Integrity for
scheduled checks and authorized baseline regeneration. Installation does not
initialize the AIDE database automatically. Operators establish and review a
baseline on the target host. See [Integrity
Requirements](../requirements/litenas-integrity.md).
The host AIDE policy hashes containerd image blobs and, on classic Docker
`overlay2`, the image layers selected after each LiteNAS image load or build.
Docker writable layers, logs, and other mutable runtime state remain
outside this image baseline. Approved image updates require reviewing AIDE
changes and regenerating the baseline.

## Malware and USB Controls

ClamAV is a package dependency. Antivirus scans eligible mounts and accepts
authorized on-demand scans; the deployed updater service supports signature
updates. Operators review scan results and scope. USBGuard is also a package
dependency and the platform includes USB Manager. Operators must review device
policy for required local storage and peripherals. These controls require
host-specific decisions after installation.

See [Post-Installation Hardening](./post-installation-hardening.md) for the
operator workflow and [Security Tooling](./security-tooling.md) for tool roles.
