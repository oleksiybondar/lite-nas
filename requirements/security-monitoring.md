# Security Monitoring Requirements

This document records the implemented security-monitoring contracts. Service
implementations and tests are the evidence for the current behavior.

- **security-monitoring/FR-001 — Log analysis:** Receive rsyslog records on a
  socket-activated Unix datagram socket, accept only configured rsyslog sender
  identities, validate each record, select it by configured source, apply
  compiled detection instances and thresholds, and publish security alert
  creation, occurrences, and resolution. The Auth service enforces authorized
  lockdown requests.
- **security-monitoring/FR-002 — Mount lifecycle:** Detect mount changes from
  mountinfo snapshots, publish typed lifecycle events, and create or normalize
  informational system alerts using readable `sysmnt` counter IDs.
  The container reopens a read-only bind of the host PID 1 mount table on
  each poll. The application log is its only writable bind mount and supplies
  records to host logrotate and Log Analysis.
- **security-monitoring/FR-003 — Antivirus:** Consume validated mount events,
  scan eligible host mounts with ClamAV through the configured host filesystem
  prefix, and publish security alerts for detections using readable `secav`
  counter IDs.
- **security-monitoring/FR-004 — Service monitoring:** Observe configured
  systemd units, publish typed state changes, and report unavailable units to
  System Logging Manager using readable `syssvc` counter IDs.
- **security-monitoring/FR-005 — Service watchdog:** Consume validated state
  events and independently poll configured units. Alert on desired runtime
  (`running` or `stopped`) and configured boot-enablement mismatches; when
  recovery is enabled, immediately start or stop the unit to restore its
  desired runtime state, then apply bounded exponential retries. Publish
  occurrences during a continuing mismatch and normalize only after 30 seconds
  of confirmed expected state. Allocate a new event ID for a later incident
  after normalization.
- **security-monitoring/FR-006 — USB device connection:** Receive kernel USB
  enumeration records forwarded by rsyslog, ignore USB root hubs, and record a
  critical security alert with the USB port and vendor/product IDs for every
  newly connected device using readable `secusb` counter IDs.
- **security-monitoring/FR-007 — Privilege and account changes:** Count sudo
  password failures with the existing PAM rules, and record critical alerts for
  sudo policy denials and privileged group membership (`secpriv`), new accounts
  with a login shell and root password changes (`secacct`), and repeated SSH
  pre-authentication failures from one source address (`secssh`).
- **security-monitoring/FR-008 — On-demand antivirus:** Accept an authorized
  administrator scan request for any existing folder on a currently mounted
  filesystem, expose task status and retry, and report completed results
  through the same security-alert path as scheduled mount scans. Scheduled
  scans remain limited to configured eligible mounts. Scheduled mount scans
  and manual scans run through the shared FIFO background-task queue. Manual
  requests and mount events are queued while another antivirus scan runs;
  bounded queue saturation is reported explicitly.
- **security-monitoring/FR-009 — PAM account lockouts:** Record one critical
  alert per account when PAM first locks it after five consecutive failed
  authentications. Add later lockouts as occurrences while they continue
  within 75 minutes. Alert separately when five lockouts occur within 75
  minutes; do not extend the PAM lockout or invoke
  an additional account action.
- **security-monitoring/FR-010 — File access probing:** File and Stream services
  log explicit access denials as `access_denied user=<username>`, using
  `anonymous` before a principal is verified. rsyslog forwards their text log
  records to Log Analysis. A configured per-user FSM raises a critical security
  alert after 51 denials within five minutes and applies a 30-minute cooldown.
  Missing files and service failures do not count as denials.
- **security-monitoring/FR-011 — Docker service audit:** Each long-running
  Docker service writes a fixed security rejection marker to its dedicated host
  log file. rsyslog reads that file through a `syslog` read ACL and its
  file-specific AppArmor grant, tags the record with the exact container name,
  and forwards it to Log Analysis. A container-specific source and rule report
  explicit rejections with a one-minute cooldown; ordinary application errors
  do not trigger these rules. New Docker services must add corresponding
  rsyslog, AppArmor, deployment ACL, source, and rule entries.
- **security-monitoring/IR-001 — Detection state machines:** Use the shared
  table-driven FSM implementation for configured detection lifecycles.
- **security-monitoring/IR-002 — Lifecycle integration:** Producers retain an
  allocated alert ID through retries, occurrences, and resolution within the
  active process. Volatile state does not guarantee cross-restart correlation.
- **security-monitoring/IR-003 — On-demand scan API:** Expose authenticated
  start, status, and retry gateway endpoints backed by antivirus-specific
  request/reply subjects and the shared background-task contracts. An
  authenticated active-task endpoint returns queued and running scans and
  signature updates so the UI can display the complete active antivirus queue.
  Scan entries identify the scan path, whether the scan was manually requested
  or started by mount reconciliation/event, and the authenticated username for
  manual requests. Signature-update entries identify the update and the
  authenticated requesting username. Task IDs are not shown as user-facing
  descriptions. A clear endpoint removes only the displayed terminal task when
  no antivirus task is queued or running.
- **security-monitoring/IR-004 — Configured detection plugins:** Construct
  compiled Log Analysis plugin types and configured instances at startup.
  Dispatch selected, validated records to each matching instance without
  loading code or creating instances in listener workers. Permit multiple
  rules to use one instance while keeping each rule's correlation state
  separate. Preserve the active rules file across package updates so
  operators can review new defaults.
- **security-monitoring/OR-001 — Detection scope:** Ship only implemented and
  verified detection rules in the default configuration. Additional rules and
  plugin types may be delivered in later releases with matching documentation
  and tests; their presence is not implied by the current SIEM deployment.

The producer-owned event ID format is `<domain>_<eight decimal digits>`;
`CONTRIBUTING.md` defines the repository-wide rule. These requirements describe
implemented behavior, not a roadmap or an assertion that every integration has
been exercised on an installed system. Compliance assessment is outside the
SIEM contract: operators use OpenSCAP with selected benchmark content. A
LiteNAS-owned host assessment or remediation service is outside platform scope.
