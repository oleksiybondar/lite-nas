# Post-Installation Hardening

LiteNAS installs a security baseline, but host hardware, network exposure, and
administrator policy still require review after installation.

## Verify Network and Memory Services

Fresh deployments install the Cloudflare Tunnel and Tailscale units disabled.
If you configure and start either tunnel, check its systemd unit and bridge
rules. Verify that Cloudflare serves
the approved web origins and that the tailnet can reach only the intended
SSH, HTTPS, SMB, and NFS services. Check access from both the LAN and the
tailnet because the same host service can have different exposure on each
path. See [Docker network access paths](docker.md#network-access-paths) for
deployment settings, ports, and enrollment.

After Deploy All or Debian installation, check the ARC and zram unit status
with `systemctl status zfs-arc-limits.service lite-nas-zram-manager.service`.
Use `swapon --show` to verify active swap. LiteNAS writes a persistent
`/etc/systemd/zram-generator.conf.d/90-litenas.conf` from
`/etc/lite-nas/zram.env`. When the system generator already activated
`zram0`, LiteNAS leaves live swap intact. After editing the environment file,
restart `lite-nas-zram-manager.service` to stage the change, then reboot
and verify the size and compression with `zramctl`. Other local generator
configuration or independently configured devices cause staging to be skipped.
Check the service journal for the reason. The ARC unit applies limits when the ZFS kernel
parameters are available.

## Operator Workflow

1. Verify the installed service, firewall, AppArmor, USBGuard, AIDE, and log
   rotation configuration against the actual host.
2. Initialize or update the AIDE baseline after planned package and policy
   changes, then review subsequent integrity reports.
3. Install OpenSCAP separately if compliance assessment is needed. Select
   benchmark content and a profile appropriate to the host, run the assessment,
   and review each result in its deployment context.
4. Record intentional deviations in [Security Policy
   Exceptions](./security-policy-exceptions.md). Apply approved host changes
   through the appropriate system or LiteNAS configuration and reassess.
5. Review SIEM alerts, malware scan results, backup recovery, and attached
   device policy as ongoing operational work.

OpenSCAP results are compliance evidence for the selected content and profile.
LiteNAS does not provide a separate assessment engine or automatic remediation
workflow. AIDE integrity checks and SIEM detections continue to serve their
own runtime purposes.

See [Preinstalled Hardened Configs](./preinstalled-hardened-configs.md) for the
packaged baseline and [Security Tooling](./security-tooling.md) for tool roles.
