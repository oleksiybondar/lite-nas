# Security monitoring services

These services form the implemented LiteNAS SIEM path: validated host records
and observations feed detection rules, alert storage, and optional email
delivery. The shipped rules and compiled plugins are the current scope. More
rules and plugin types may be added in later releases after implementation and
verification; active rule drop-ins are preserved across upgrades.

## Capability references

The implemented host SIEM collects selected records and service events,
correlates them with configured rules, persists alert state and occurrences,
supports operator review, and performs selected bounded responses. The
references below identify related control areas and the scope of the shipped
capabilities.

| Reference area                                                                                                                                                                                                              | LiteNAS capability                                                                                                                                                                   | Scope and limit                                                                                                                                                               |
| --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [IEC 62443-3-3 FR 6, SR 6.1 and SR 6.2](https://webstore.iec.ch/en/iec_catalog/product/preview/?id=L3B1Yi9wZGYvcHJldmlldy9pbmZvX2llYzYyNDQzLTMtM3tlZDEuMH1iLnBkZg%3D%3D): audit log accessibility and continuous monitoring | Security Logging Manager exposes alerts and occurrences to the CLI and admin panel; Log Analysis and Network Security continuously evaluate selected inputs.                         | Implemented for the configured host sources; no claim of complete IACS monitoring or an achieved IEC security level.                                                          |
| [CIS Controls v8.1 Control 8](https://cas.docs.cisecurity.org/en/latest/source/Controls8/): collect, alert, review, and retain audit information                                                                            | Selected rsyslog records feed detections; alert occurrences are persisted with bounded retention and selected alerts are emailed.                                                    | Substantial local capability. Retention policy, storage adequacy, time synchronization, and review cadence require host-specific operation and evidence.                      |
| [CIS Controls v8.1 Control 13](https://cas.docs.cisecurity.org/en/latest/source/Controls13/): centralize security event alerting and monitor network activity                                                               | Several LiteNAS producers feed Security Logging Manager; Network Security correlates UFW blocked attempts and network snapshots.                                                     | Implemented for this host, not an enterprise-wide asset or network coverage measure.                                                                                          |
| [NIST SP 800-53 Rev. 5 AU-6, SI-4, and IR-4](https://csrc.nist.gov/pubs/sp/800/53/r5/upd1/final): audit review, system monitoring, and incident handling                                                                    | Rules create actionable alerts; operators can inspect and acknowledge them; Security Automation can block selected sources, revoke matched sessions, or terminate verified sessions. | Technical support for these activities exists. An organizational review process, incident procedure, and measured response effectiveness are outside the repository evidence. |

The comparison is a capability crosswalk, not a control compliance assessment.
IEC 62443-3-3 assigns system security levels in an industrial automation and
control system context; LiteNAS is not presented as an assessed IACS. The
[automation reference](security-automation-reference.md) lists shipped rules,
privilege boundaries, and disabled actions. The delivery limits below explain
where events can be lost during restart or queue exhaustion.

The security services run as separate unprivileged Go processes. Within each process, polling, NATS input, scanning
or evaluation, and reporting run as bounded workers. `shared/go/fsm` supplies typed transition tables and a
bounded keyed memory store; Resources Monitor and LiteNAS Integrity use it for their existing incident
lifecycles. Snapshot collection in metrics services is stateless and was not migrated.

| Service                | Input and output                                                                                                                                                                                                                                  | Default                                                                                                                                                                                                                                                                |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Log Analysis           | Receives rsyslog records on a socket-activated Unix datagram socket; publishes security alert lifecycle and optionally calls `auth.rpc.lockdown.set`                                                                                              | One-shot auth-failure alerts; 3 known-account failures or 3 unknown-account failures in 2 minutes with a 3 minute cooldown; account lockout and fifth-lockout alerts; one critical, emailed alert per newly connected USB device; source probing and lockdown disabled |
| Network Security       | Subscribes to Log Analysis UFW blocked TCP attempt events and Network Metrics snapshots; reports port scans, horizontal scans, and repeated blocked attempts                                                                                      | Each detector defaults to 12 attempts in 2 minutes with a 30 minute cooldown                                                                                                                                                                                           |
| Mount Monitor          | Reads host PID 1’s live mount table at `/mnt/host/mountinfo`; publishes `mount.events.lifecycle` and system alerts                                                                                                                                                                | 5 second poll; first snapshot is a baseline; configured path exclusions suppress routine session and Docker mounts                                                                                                                                                    |
| Antivirus              | Subscribes to host mount events and reconciles the recursively bind-mounted host filesystem; runs `clamscan` in the mapped host path; reports clean scans as normal info events, incomplete scans as warnings, and malware as error events in Security Logging Manager; cancels scans when mounts disappear | One scan at a time; `vfat,exfat,ntfs,ntfs3,ext4` under host `/media` or `/mnt`; container prefix `/mnt/host`; 30 minute timeout |
| System Service Monitor | Probes configured systemd units; publishes `service.monitor.events.state` and system alert lifecycle                                                                                                                                              | 10 second poll; units in `system-service-monitor.conf`                                                                                                                                                                                                                 |
| Service Watchdog       | Subscribes to service events and checks the configured list in batches on each tick; reports runtime and enablement mismatches with alert occurrences and normalizes incidents after 30 seconds in the expected state; starts or stops allowlisted units | 10 second poll, immediate corrective action when enabled, 1 minute exponential retry backoff, at most 3 attempts                                                                                                                                                     |

The Watchdog's target list is independent of the Service Monitor list. Each target has an explicit desired
runtime state (`running` or `stopped`), an optional expected boot-enablement state, and a per-service recovery
switch. Administrators manage the complete list at **System → Service monitoring**; the searchable picker uses
the system-service inventory and excludes already selected units. Adding a target requires an explicit runtime
state and recovery choice. Applying a changed list persists it in `service-watchdog.conf` and restarts Watchdog.
An omitted `expected_state` in an older configuration retains the prior behavior by defaulting to `running`.

When recovery is enabled, Watchdog immediately starts a target expected to run or stops a target expected to
remain stopped. It reports recurring mismatches as alert occurrences. A mismatch must remain corrected for 30
seconds before its incident is normalized; a later mismatch receives a new event ID. The 10-second
normalization timer is separate from the regular reconciliation tick. Watchdog still reports unexpected
enablement changes for targets with an enablement expectation. Its systemd unit is ordered after every target,
so systemd stops Watchdog first during normal shutdown and reboot. Host Polkit allows Watchdog to start or stop
any syntactically valid `.service` unit, so production can add targets without changing the rule. The Watchdog
process itself requests corrective actions only for configured units with `recover=true`. This is a broader
host permission if the Watchdog process or account is compromised.

Mount Monitor's `[mounts] excluded_mount_prefixes` is a comma-separated list of
absolute, clean directory paths. A path and all mounts beneath it are omitted
before lifecycle events or system alerts are queued. The shipped list is
`/run/user,/run/netns/litenas-scan-test,/run/docker/netns,/var/lib/docker/zfs/graph`;
other mounts remain
observable. Antivirus separately excludes the same paths in its `[scan]`
configuration, in addition to its filesystem type and mount path allowlists.

## Log Analysis ingress

rsyslog forwards selected records through `/etc/rsyslog.d/30-lite-nas-log-analysis.conf`. Its `omuxsock` action
sends one JSON object per datagram (`timestamp`, `facility`, `input`, `program`, `message`) to
`/run/lite-nas-log-analysis/rsyslog.sock`. `lite-nas-log-analysis.socket` owns that socket (mode `0620`, group
`adm`, credentials passing on), so records queue in the kernel while the service restarts. rsyslog keeps a
disk-assisted action queue in its work directory while the socket is unavailable. If that queue is full, rsyslog
discards only records for this action; it does not stall host logging. The rsyslogd AppArmor include
`/etc/apparmor.d/rsyslog.d/lite-nas-log-analysis` allows the send.

Log Analysis accepts a datagram only when the kernel-attached sender UID belongs to an account in
`sender_users` (default `syslog,root`; missing accounts are skipped). It rejects unknown JSON fields, trailing
data, NUL bytes, malformed timestamps and records longer than 4 KiB, then logs the rejection. Each `sources`
entry in `rules.d` selects records by `facilities`, `inputs` and `programs`. Every non-empty list must match,
and `format` (`auth`, `kernel`, or `access`) chooses the compiled field extraction. The shipped `kernel` source selects
`inputs: ["imklog"]` rather than the `kern` facility, because local processes can claim a facility but not the
input module. Authentication-facility records can still be written by any local process through `logger`, as
with the previous file source.

The `imklog` source represents the host kernel, which containers share; it is
not a per-container `dmesg` stream. Do not copy all host kernel records into
each container's log directory. Container attribution belongs to the tagged
application-log sources and their container-specific rules.

Rules can provide `account_pattern` with exactly one capture group when a
selected log format places the account outside the parser's existing fields.
The dispatcher applies that capture after the rule matches and uses it as the
per-account correlation key. A missing capture is logged and the observation
is skipped.

### Rule and plugin configuration

`rules.d` has three lists. A `source` selects forwarded rsyslog records; a
`rule` matches a source record and produces an observation; an `instance`
applies one compiled FSM plugin to those observations. Add a rule that names an
existing instance when its timing and key policy fit. Add another instance of
an existing plugin type when the threshold, window, cooldown, or key policy
differs. Each rule keeps separate FSM state even when several rules share an
instance, because the state key is `rule ID / tracked key`. With `key_by: account`,
each account has its own count, window, cooldown, and alert ID within
that rule; `source` does the same per source address. For `global`, there is
one state entry per rule. An observation for one entry cannot advance or reset
another entry.

Log Analysis broadcasts one shared one-second timer tick to its plugin workers.
Each worker checks its own FSM deadlines and still checks them before
processing an observation. A busy worker keeps at most one pending tick and
does not delay deadline checks in other workers.

The packaged Nginx access-denied rule alerts on HTTP 403 responses, not 401
responses. A 401 can be a normal expired-access-token response immediately
followed by a successful token refresh and retry.

Each rule also has a human-readable `name`, an `explanation` of what it detects,
and `possible_reactions` containing operator response guidance. These fields
are provided for the packaged rules. Older custom rules without metadata
continue to load; operators can add all three fields to those rules. The security-role-protected
`GET /api/security/log-audit/rules` endpoint returns that metadata with each
rule's configured detection and alert settings. The gateway requests the
catalog from Log Analysis on `log-analysis.rpc.rules.list`; Log Analysis checks
the operator's current access token and security role before returning it.

Rules assigned to the same instance also share that instance's `max_keys`
capacity and 32-observation input queue. If the shared capacity fills, the
plugin logs an error and cannot track a new rule/key combination until an
inactive entry expires. Give rules separate instances when they need separate
capacity or queue limits, even if their timing and key policy are identical.

| Plugin `type`     | `threshold`                     | `key_by`              | First alert                             |
| ----------------- | ------------------------------- | --------------------- | --------------------------------------- |
| `immediate`       | Always one                      | `global`              | First matching record for the rule      |
| `threshold`       | Configured count                | `global`              | Count reached for the rule              |
| `keyed_threshold` | Configured count, including one | `account` or `source` | Count reached for one account or source |

For a per-account alert on the first record, use `keyed_threshold` with
`threshold: 1`, as `pam_account_lockout` does. For a fifth-lockout alert, use a
separate `keyed_threshold` instance with `threshold: 5`. All three types use
the same occurrence lifecycle: the first detection creates an alert, each
matching record during cooldown adds an occurrence to that alert, and every
occurrence restarts the cooldown. The next matching record after a complete
cooldown with no observations starts a new alert. A threshold above one counts
records in a fixed `window` measured from the first record; if the threshold
is not reached in that window, the count resets. Cooldown changes alert
correlation, not PAM's account lock time. State is held in memory and resets
when Log Analysis restarts.

| Instance key      | Meaning                                                                     |
| ----------------- | --------------------------------------------------------------------------- |
| `id`              | Unique instance name referenced by rules                                    |
| `enabled`         | Construct this instance at startup                                          |
| `type`            | One of the compiled types above                                             |
| `threshold`       | Count needed before the first alert; forced to one for `immediate`          |
| `window`          | Fixed counting interval before detection                                    |
| `cooldown`        | Quiet period for grouping later records as occurrences                      |
| `idle`            | Maximum inactive state lifetime; must exceed `cooldown`                     |
| `key_by`          | `global`, `account`, or `source` as allowed by the plugin type              |
| `max_keys`        | Bound on tracked rule/key combinations across all rules using this instance |
| `event_id_prefix` | Optional override of the file's default event ID prefix                     |

| Rule key             | Meaning                                                   |
| -------------------- | --------------------------------------------------------- |
| `id`, `enabled`      | Unique rule name and whether it runs                      |
| `source`             | ID of the selected rsyslog source                         |
| `category`           | Alert category                                            |
| `pattern`            | Required RE2 match against the message                    |
| `require`, `exclude` | Additional matches that must be present or absent         |
| `account_pattern`    | Optional RE2 pattern with one capture for the account key |
| `instance`           | ID of the plugin instance that receives matches           |
| `severity`           | `info`, `warning`, `error`, or `critical`                 |
| `email`              | Request email for an alert at any severity                |
| `lockdown`           | Request Auth lockdown after a critical alert is created   |

The file also defines `event_id_prefix` and `sources`. Each source has an `id`,
an `auth` or `kernel` `format`, and at least one selector from `facilities`,
`inputs`, or `programs`. Selectors within a list are alternatives; populated
lists must all match. New auth-facility rules usually reuse the shipped `auth`
source. For a source-keyed rule, the current parser reads `rhost=` or the
supported OpenSSH address forms; a different address format needs a new field
extractor. `success_pattern` remains accepted for older rule files, but the
current plugins ignore success observations, so it does not reset a counter or
resolve an alert. Do not use it for new rules. Configuration is bounded to 16
sources, 64 instances, and 128 rules; an unsupported plugin type or malformed
rule fails at startup.

LiteNAS ships only this drop-in, not a full `rsyslog.conf`. It relies on the distribution configuration loading
`imklog`, setting `$WorkDirectory`, and including `/etc/rsyslog.d/*.conf`; Debian and Ubuntu defaults do. The
Log Analysis deployment (`deploy-all.sh`, `deploy-log-analysis.sh`, and the Debian package) installs the drop-in
and the rsyslogd AppArmor include as `root:root`. It then recreates the socket, starts the service, validates the
full rsyslog configuration with `rsyslogd -N1`, reloads the rsyslogd profile when it is loaded, and restarts
rsyslog. Active rules that still use the removed `rsyslog_auth` file source are moved to
`rules.json.pre-rsyslog-socket` and replaced by the packaged drop-ins.

The shipped authentication rules, all critical and emailed unless noted:

| Rule                           | Selects                                                                                         | Instance and IDs                                                                                           |
| ------------------------------ | ----------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| `pam_*` (existing)             | PAM `auth` failures for `litenas-auth`, `sshd`, `login`, `su`, `su-l` and `sudo`                | Existing thresholds, `secauth`                                                                             |
| `pam_account_lockout`          | The `pam_faillock` record emitted when an account first reaches five failures                   | Per-account alert; later lockouts are occurrences until 75 minutes pass without another lockout, `secauth` |
| `pam_repeated_account_lockout` | Five lockout records for one account within 75 minutes                                          | Critical emailed alert with a 75-minute quiet-period cooldown; no extra account action, `secauth`          |
| `sudo_policy_violation`        | Classic sudo `user NOT in sudoers`, `user NOT authorized on host`, `command not allowed`        | Immediate, `secpriv`                                                                                       |
| `privileged_group_membership`  | shadow-utils adds to `sudo`, `admin`, `adm`, `root`, `wheel`, `shadow`, `disk`, `docker`, `lxd` | Immediate, `secpriv`                                                                                       |
| `login_account_created`        | `useradd` accounts whose shell is not `nologin` or `false`                                      | Immediate, `secacct`                                                                                       |
| `root_password_changed`        | PAM `chauthtok` password change for `root`                                                      | Immediate, `secacct`                                                                                       |
| `ssh_preauth_probing`          | OpenSSH `Invalid user` and `Failed … for <valid user>` records                                  | 10 per source in 5 minutes, `secssh`                                                                       |

`sudo` is not part of the PAM success pattern: sudo opens a session for the target account on every allowed
service-account command, which would otherwise reset guessing state. The sudo denial reasons match classic sudo
(Debian). Ubuntu 26.04 defaults to sudo-rs, whose syslog denial format has not been confirmed, so that rule may
not trigger there. The SSH rule counts one record per invalid-user connection and one per failed attempt for an
existing account. Detection messages now include the extracted source address when one is present.

## Host PAM policy

The auth-service deployment enables two `pam-auth-update` profiles in the host
`common-auth` and `common-account` stacks. `/etc/security/pwquality.conf` requires
at least nine characters, upper and lower case, a digit, and a special
character, including for root password changes. `/etc/security/faillock.conf`
locks an account after five consecutive failures in 15 minutes and unlocks it
after 15 minutes. Root uses the same lockout time. Tallies in
`/var/lib/faillock` survive a reboot. This applies to PAM services using the
host common stacks, including LiteNAS, SSH password authentication, login,
su, and sudo password authentication. SSH public-key logins and sudo commands
that skip password authentication do not create password failures.

The Docker service audit rules are in `rules.d/docker-audit.json`. Each current
container has a separate `imfile` input, an exact container-name tag, and a
source that requires `local0`, `imfile`, and that tag. The service logs a fixed
`security_audit event=...` marker when it rejects an authorization or validated
request. The matching rule alerts once per rejection burst with a one-minute
cooldown. rsyslog reads only the listed host log files through its AppArmor
include and `syslog` read ACLs. These rules do not treat ordinary application
errors as security incidents.

The Log Analysis rules count the one `pam_faillock` record emitted when a new
lockout begins. Rejected retries during an existing lockout are not counted.
The fifth-lockout rule resets its count if 75 minutes elapse before the fifth
lockout. The first package upgrade from `rules.json` migrates existing settings
to `rules.d`, adds newly packaged rules, and archives the old file as
`rules.json.pre-dropins`. Later upgrades preserve installed drop-ins, so new
IDs added to an existing subsystem file still need operator review. A
CIS/OpenSCAP result depends on the selected
distribution benchmark and the installed host configuration. For example,
the Ubuntu 24.04 CIS OpenSCAP profile requires a 14-character minimum and no
more than four failures before lockout, so the requested nine-character and
five-failure policy needs benchmark tailoring to pass those checks. This
policy is not itself a certification result.

AppArmor denials and kernel taint messages are not shipped as rules yet. The Go
runtime reads cgroup `cpu.max` to adapt to container CPU quotas. Go container
profiles allow this read through the shared Go base abstraction, a narrow
explicit rule, or an existing task-specific read-only sysfs rule. Tune other
recurring denials in their owning profiles instead of suppressing audit
logging globally. The kernel prints its taint notice only once per boot, and
out-of-tree ZFS modules trigger it at boot, so a later unsigned module would
not be reported.

To process more records, extend the selection condition in the rsyslog drop-in, add a matching source and rules
to the active `rules.d` directory, then restart rsyslog and Log Analysis. Records that no source selects are ignored.

Network Security receives the separate, validated `network.security.events.firewall_attempt` event
for each UFW blocked TCP probe selected from trusted `imklog` records. Three
instances of the shared FSM count distinct ports per source and destination,
distinct destinations per source and port, and repeated attempts per source,
destination, and port. Each defaults to 12 observations in 2 minutes with a
30 minute cooldown. Only the timestamp from a validated network snapshot is
queued for alert context; snapshots alone cannot identify a scan. UFW logging and rsyslog forwarding
must be active, and allowed or rate limited probes do not contribute to the count.

The `usb_device_connected` rule matches kernel `New USB device found` records, excludes Linux root hubs
(`idVendor=1d6b`), and uses the `usb_device_event` instance with its own `secusb` event ID prefix. The alert text
contains only the USB port and hexadecimal vendor/product IDs; device-reported names and serials are not copied
because the device controls them. Devices that are attached at boot are enumerated again on every boot and
raise an alert each time. To allowlist a known device, add an `exclude` pattern such as
`idVendor=0781, idProduct=5583` to the rule. USBGuard still decides whether the device is authorized.

## Message and worker ownership

All transport callbacks validate size and schema before forwarding into a service owned channel. The Mount
Monitor and Service Monitor own bounded observation and outbound queues; a single outbound worker publishes to
NATS. Antivirus owns a 64 entry mount input, scan job, result, and report queue. Watchdog owns a 32 entry
notification and effect queue plus 16 entry recovery queues. Log Analysis owns a 64 entry record queue, one
bounded input per constructed plugin, and a 64 entry detection queue. Its single rsyslog receiver produces
the record queue, and the runtime closes it after the receiver stops. The dispatch worker sends separate copies
to every matching plugin. Producers stop before their channel is closed, and NATS subscriptions drain before
input closure. Cancellation prevents blocked sends during shutdown. Reporting retries while running, then logs
any pending effect that cannot be delivered at stop.
Network Security constructs its port scan plugin at startup and owns a 128 entry firewall attempt
queue, an 8 entry snapshot queue, and a 64 entry alert queue. NATS callbacks validate inbound
events before sending them to the coordinator; one outbound worker sends security alerts.

Both new lifecycle subjects use versioned JSON and have explicit NATS publisher and subscriber ACLs. Antivirus
treats mount messages as hints and verifies the live mount identity before scanning; it also scans eligible
mounts present on startup. Watchdog verifies systemd state and its configured allowlist before every recovery
decision, so missed, duplicate, or stale NATS events do not authorize an action. The current NATS integration
uses core NATS, so mount notifications and queued effects are not durable across a crash. Watchdog's periodic
reconciliation and Antivirus startup reconciliation recover current host state; historical transitions and an
unfinished alert publication may be lost. Correlation keys are stable per rule, mount, or unit to reduce
duplicate manager incidents.

`mount.events.lifecycle` carries version, event ID, action (`mounted`, `unmounted`, `changed`), kernel mount ID,
mount point, source, filesystem type, and observation time. `service.monitor.events.state` carries version,
event ID, unit, condition, systemd `ActiveState`, `SubState`, `Result`, restart count, and observation time.
Neither contract is an authorization signal. Producers use stable identities for a given transition; consumers
validate payloads and read current host state where an action depends on it.

## Auth and email behavior

Auth lockdown state is persisted in `/var/lib/lite-nas-auth/lockdown.json`. While active, new user logins and
refreshes are denied. Service token login and refresh remain available. Log Analysis has no enabled lockdown
rule in the sample configuration. To enable one, an administrator must set `lockdown: true` on a critical rule
and review the impact before restarting Log Analysis. The RPC has a NATS ACL limited to Log Analysis and Auth;
Auth owns enforcement and its state change event.

Security alerts follow the existing Security Logging Manager and Security Email Notifier path; no new SMTP
client is used. The security notifier sends every alert it receives, regardless of severity or the publisher's
optional email flag. The shipped Log Analysis rules also set `email: true` for every configured detection. Email
delivery still requires configured recipients and a working local Postfix relay. Transport or SMTP failure must be
checked in the corresponding service logs.
Monitor event IDs follow the resources monitor's readable prefix and eight-digit counter format:
`sysmnt_00000001` for mounts, `syssvc_00000001` for service availability,
`secauth_00000001` for authentication, `secusb_00000001` for USB devices, `secav_00000001` for antivirus,
and `secnet_00000001` for network scans.
Log Analysis uses the configurable `event_id_prefix` in `rules.d` (shipped as `secauth`); an instance may
override it with its own `event_id_prefix` (shipped as `secusb` for USB devices). One counter is shared across
detector instances. Counters use the existing startup-time seed
and are volatile; they do not guarantee uniqueness across restarts. Mount correlation is kept
in memory, so a monitor restart loses the IDs needed to normalize pre-restart mount alerts.
Historical event IDs remain unchanged.

## Installation and operations

`deploy-all.sh`, individual `deploy-<service>.sh` entrypoints, and the single `lite-nas` Debian package install
the binaries, NATS and auth identity certificates, dedicated users, systemd units, AppArmor profiles, and the
packaged systemd Polkit policy. ClamAV, Polkit, and USBGuard are package dependencies because the default deployment
enables Antivirus and protects USBGuard. Service `.conf` files and the live Log Analysis rules preserve
administrator edits across local deploys and Debian package upgrades. The packaged default is
`configs/etc/lite-nas/log-analysis/rules.d`; the active rules are
`/etc/lite-nas/log-analysis/rules.d`. Edit the relevant subsystem JSON drop-in to add or change audit detections, then
restart Log Analysis with `sudo systemctl restart lite-nas-log-analysis.service`. On a fresh install, deployment
copies the packaged drop-ins into `/etc`; later deployments preserve installed
files and add newly packaged subsystem files. To review a new packaged rule,
compare its drop-in with the installed file before merging changes.
`common.json` holds the shared event ID prefix and source selectors. Other
JSON files hold instances and detections by subsystem. Additional regular
`*.json` files are loaded automatically at startup; duplicate IDs or invalid
cross-file references stop startup.
No embedded passwords or keys are in sample configs. Mount
Monitor and System Service Monitor have the operator group needed for system alerts; Antivirus has operator and
security groups; Watchdog, Log Analysis, and Network Security have the security group. Network Security runs
as `lite-nas-network-security` without Linux capabilities and with its AppArmor profile selected by systemd.
It runs from a Stage 0-based image with a read-only root filesystem, mapped host UID/GID, host networking for
loopback NATS, and read-only configuration and certificate mounts. Its generated identity mapping and certificates
are included in backup/restore coverage.
Its NATS account subscribes only to firewall attempts and network snapshots and publishes only the subjects
needed for Auth and security alert delivery. The backup specifications include its configuration, systemd
unit, AppArmor profile, NATS authorization, and transport and identity certificates. Log Analysis no longer reads
log files and
is not added to `adm`; deployments made before the socket ingress keep that existing membership until it is
removed manually. The Antivirus Go service runs as its mapped non-root account. It invokes only
fixed ClamAV and systemd commands through its image-local sudoers policy. The
container starts a fixed `setpriv` entrypoint as root only long enough to drop
to the mapped UID/GID and explicit supplementary groups. The profile permits
the required `setpriv`, `setuid`, and `setgid` startup transition. The service
retains only the ambient `CAP_DAC_READ_SEARCH` capability so it can resolve
and read protected host paths; this capability does not grant writes. The host
root filesystem is mounted read-only at `/mnt/host`, and the scanner never
follows symlinks or crosses filesystems. The host `rslave` bind propagates
newly mounted filesystems into the container; `host_prefix` maps host mount and
on-demand paths to their container locations. Docker's `no-new-privileges`
option is intentionally not set for this container because the fixed sudoers
rules require privilege elevation for scanning and updater control.
The Antivirus AppArmor profile must allow both `/usr/bin/sudo` and
`/usr/bin/sudo.ws` with inherited execution (`ix`). On systems where `sudo`
resolves to `sudo.ws`, AppArmor reports the resolved executable path; omitting
that exact rule blocks the update request before it can start the updater unit.
The Integrity and USB Manager container profiles also allow the resolved
`/usr/bin/sudo.ws` executable with `ix`; their image-local sudoers policies
continue to restrict elevation to the fixed AIDE and USBGuard commands.
The container mounts `/run/dbus/system_bus_socket` and uses fixed `busctl`
calls to start and query the updater through `org.freedesktop.systemd1`.
AppArmor permits only system-bus messages to that peer. The sudoers rules
allow only the exact start and state-query calls for the updater unit; the
updater remains a separate container with write access only to the host
signature database.
The profile also grants read access to `/etc/pam.d/sudo`, `/etc/pam.d/other`,
all `/etc/pam.d/common-*` files as read-only, plus read-only access to the
image-local `/etc/sudoers.d/` directory and its files. `sudo` reads the included
directory, including its `README`, while loading its policy. The directory is
not mounted from the host and is not writable by the service, so these AppArmor
read rules do not grant permission to modify sudo policy. Without the required
reads, AppArmor can make sudo abort before the fixed command runs.
The authentication abstraction permits PAM's `unix_chkpwd` helper transition;
the profile also grants read-only access to `/etc/login.defs`, which PAM reads
during account validation.
The image inserts an account-only `pam_succeed_if` exception for
`lite-nas-antivirus` before the common account stack. The host service account
remains locked; only the image-local, exact-command NOPASSWD sudoers rules can
authorize its privileged operations. Host `/etc/shadow` is not mounted.
The updater overrides FreshClam's configured file log with `/dev/null` and
uses `--stdout`; this keeps the host-mounted configuration unchanged while
sending updater output to the systemd journal. Its AppArmor profile allows the
logger to lock `/dev/null` during initialization.
The packaged profile is installed and reloaded during deployment.

The Services Manager runs systemd CLI operations from its bounded Go worker as its mapped non-root identity over
the host system bus. It uses Polkit for start/stop/restart and enable/disable. Systemd's `manage-unit-files` Polkit
check carries no operation or unit details, so the manager account receives the broad unit-file management action.
Systemd's policy also implies related unit-management and daemon-reload authorizations, so this permits operations
beyond the manager RPC surface and is a documented compromise-impact tradeoff.
Watchdog-policy updates atomically replace `/etc/lite-nas/service-watchdog-policy/targets.conf` through a
dedicated directory mount and restart Watchdog; Watchdog sees that directory read-only. The policy is backed up
with Watchdog configuration. Neither container receives `/run/systemd/private`. Watchdog's own policy limits its
normal recovery targets, while its Polkit start/stop permission remains a separate compromise-impact tradeoff.

Change other service settings under `/etc/lite-nas/`, then restart that unit. Watchdog target changes can be made
through the admin page; the Polkit rule does not need regeneration.
Review `journalctl -u lite-nas-<service>` and
`/var/log/lite-nas/<service>.log` for queue,
probe, scan, and delivery failures. `systemctl is-active` and `systemctl is-enabled` show current state; service
state events are observations rather than proof of a human action. Rollback uses the previous single package and
preserves `/etc/lite-nas` and `/var/lib/lite-nas-auth`; uninstall follows the existing package removal policy
and does not delete shared logs or identities.

## Known delivery limits

The FSM counters and cooldowns, monitor incident state, and outbound queues are volatile. Process restart
rebuilds current host state where possible, but it cannot guarantee a pending manager effect. Records already
read from the socket but not yet dispatched at shutdown are lost; records still queued in the socket or in
rsyslog's action queue are delivered to the next process. The Auth lockdown state and its pending state-change
event are persisted separately. Full
lossless event delivery would require a durable transport or outbox and is not provided by the current core NATS
infrastructure.
