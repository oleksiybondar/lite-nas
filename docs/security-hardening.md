# Security Hardening

## Purpose

LiteNAS is intended to deploy a security-focused host baseline for a dedicated
NAS environment. That baseline reduces common risk by installing selected
security packages, deploying repository-managed configuration, and enabling
default controls that fit the LiteNAS operating model.

This document explains the overall hardening model and how the related
documentation is organized.

## Scope

LiteNAS hardening work is split into three areas:

1. Preinstalled and preconfigured hardening shipped by the LiteNAS Debian
   package.
2. Post-installation hardening work that depends on the target host,
   environment, and operational requirements.
3. Intentional policy exceptions where a generic benchmark recommendation does
   not fit the LiteNAS Raspberry Pi and NAS deployment model.

LiteNAS does not claim that package installation alone produces a fully
hardened host for every environment. Real deployments still require operator
review, host-specific decisions, and ongoing assessment.

## Baseline Model

The LiteNAS Debian package applies a host baseline that includes:

- installation of selected security-related packages
- deployment of pre-hardened LiteNAS-managed configs
- deployment of service and system integration files
- enablement of baseline controls that are safe for the intended platform

This baseline is designed to move the host closer to a secure dedicated NAS
profile immediately after installation, while still allowing later
environment-specific refinement.

## Container and Host Control Boundary

LiteNAS service images include their application code and runtime dependencies.
Compatible images extend the hardened LiteNAS base; documented exceptions use
another base. The long-running Docker units use a read-only container root
filesystem, a restricted capability set, and a service AppArmor profile.
Docker applies `no-new-privileges` where the service can run with it. The
[service-specific exceptions](docker.md) document required privilege transitions. Logs,
state, model updates, and required host resources use explicit bind mounts;
these writable mounts remain mutable even when the container root is read-only.

LiteNAS runs its integrity and log-audit controls on the host rather than
installing AIDE or rsyslog in each image. Host AIDE checks covered Docker image
storage against an operator-approved baseline, including containerd image
blobs and the selected classic `overlay2` image layers. The read-only root
filesystem blocks application writes to image-backed paths during normal
container operation. AIDE can report unexpected changes to the covered stored
image bytes; it does not prevent tampering, prove which image a running unit
started, or cover writable container and bind-mount state. Approved image
updates require a reviewed AIDE baseline change.

Each container writes its application audit events to a dedicated host log
file. Host rsyslog reads those files through file-specific permissions and
forwards selected events to the same Log Analysis pipeline used for host
records. Rules select the exact container tag and explicit security event
marker. Container stdout and stderr also reach the host systemd journal;
they are a separate output from the application audit files.

Disk encryption, including BitLocker on a Windows host or a Linux storage
encryption scheme, belongs to the host or underlying storage, not to the
container image. LiteNAS does not configure BitLocker or LUKS as part of its
container deployment. An operator must assess and configure encryption for
the actual host and storage if required.

## Network Access

Cloudflare Tunnel reaches Nginx over its dedicated bridge. The Tailscale
bridge permits tailnet connections to the host's SSH, HTTPS, SMB, and NFS
ports. These ingress paths use host-owned nftables rules. Nginx, Samba, and
NFS listen on the host network, with exposure controlled by their listen
addresses and host firewall policy.

Tailscale loads default-deny container input, forwarding, and output policy
from image-backed files at startup. The daemon retains `NET_ADMIN`, `NET_RAW`,
and access to `/dev/net/tun` for tunnel operation. Its host-side bridge policy
is enforced outside the container. Cloudflared runs without Linux capabilities
and relies on its host-side bridge policy.

The target is workload-specific default-deny inbound and outbound traffic
with explicit network and port allowlists. The rules must be enforced at the
network namespace or by the host. A read-only Docker image alone cannot apply
an independent policy to a host-networked service. Enforcement today includes
the shipped host-side tunnel rules and the Tailscale container rules. The isolated NATS role bridges,
mTLS identities, and subject policies provide separate controls. Existing
host-networked clients retain their loopback dependencies until migration.
On those containers, host firewall rules and service listener policy govern
IP reachability. Mounted host resources and the rsyslog Unix socket depend on
mount and Unix access controls.

See [Docker network access paths](docker.md#network-access-paths) for the
deployed bridges and service paths.

## Defense-in-Depth and Authorization

LiteNAS uses multiple controls with different responsibilities. They are
complementary layers: a failure or misconfiguration in one should not
automatically remove the others.

1. **Container isolation** uses namespaces, mounts, capabilities, and resource
   controls to constrain a service. Containers share the host kernel; this is
   software isolation, not physical isolation.
2. **Systemd** controls service lifecycle, resource limits, and unit-level
   sandboxing. Verify which controls reach a Docker-launched process; do not
   assume the Docker client's unit sandbox automatically confines the
   container.
3. **AppArmor** restricts the files, capabilities, signals, and other mediated
   operations available to a process, including a container where a profile is
   applied.
4. **Polkit** authorizes specific privileged operations requested through
   system services such as systemd. It is an authorization mechanism, not a
   process sandbox or a replacement for Unix file permissions.

Application RBAC and Unix permissions are separate, cumulative checks. RBAC
approval does not grant access to host files, devices, or sockets that the
executing process's UID, groups, and ACLs do not permit. The operating system
checks the identity that actually performs the operation; a service does not
automatically act with the logged-in caller's Unix identity. Any privileged
delegation must be explicit, narrowly scoped, and auditable.

Security and operational automation provide an additional response and
mitigation layer. Their actions must also be constrained, authorized, and
logged; automation does not replace preventive controls. Current automation
capabilities are evolving, so operators must rely only on actions documented
and implemented for the deployed version.

## Runtime Hardening Model

After installation, operators review the host's security posture, use OpenSCAP
with suitable benchmark content and a selected profile for compliance
assessment, and apply host-specific changes after reviewing the results.
LiteNAS does not provide generic automatic remediation of benchmark findings.
Service-specific security and operational automation may perform scoped
mitigation actions, but these are a distinct response capability and do not
replace operator review or the preventive controls described above.

## Policy Exception Model

LiteNAS may intentionally differ from generic CIS, NIST, or similar benchmark
recommendations when those recommendations conflict with the practical needs of
the target platform.

These exceptions must be documented explicitly rather than left implicit. Each
exception should capture:

- the upstream recommendation or control intent
- the LiteNAS decision
- the operational reason for that decision
- the risk introduced by the deviation
- the compensating controls or operator expectations

## Related Documents

- [Preinstalled Hardened Configs](./preinstalled-hardened-configs.md)
- [Post-Installation Hardening](./post-installation-hardening.md)
- [Security Tooling](./security-tooling.md)
- [Security Policy Exceptions](./security-policy-exceptions.md)
- [Dockerized Services](./docker.md)

## Moments Contact Avatar Lookup

Moments lets an authenticated user save a Unix login and optional display names
in their own private contacts list without checking whether the account exists.
The UI may request that login's fixed avatar path through File Service. File
Service serves a cross-user avatar only when the home account and fixed profile
file pass its ownership, world-readable mode, type, and size checks. Unknown
accounts and missing or ineligible avatar files return the same `404 not_found`
response, so the avatar request does not distinguish those cases. A successful
avatar response does confirm that the login has an eligible public avatar; this
is a low-severity account-enumeration signal. Contacts remain private to their
owner, and Moments does not provide a user-search endpoint. Gallery sharing
still resolves a login through RBAC when the user actually grants access.
