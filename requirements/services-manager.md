# Services Manager requirements

- `services-manager/FR-001`: List loaded and installed systemd system service units by authenticated NATS RPC,
  returning unit name, load, active and substate, description, and enablement where available.
- `services-manager/FR-002`: Expose start, stop, restart, enable and disable RPCs for any syntactically valid
  system service unit.
- `services-manager/FR-003`: Expose authenticated Get and Update RPCs for the complete Watchdog target list.
  Update validates targets against the system service inventory, atomically persists desired runtime state,
  expected enablement, and per-service recovery in a dedicated host policy file, and restarts Watchdog to apply
  a changed list.
- `services-manager/SR-001`: Require a valid LiteNAS access token carrying administrator-equivalent `admin` or
  `sudo` role for every RPC, including list.
- `services-manager/SR-002`: Reject malformed JSON, unknown fields, oversized requests, invalid unit names, and
  option-shaped operands before invoking systemctl.
- `services-manager/IR-001`: Use one dedicated service account, a bounded worker
  queue, and host authorization through systemd Polkit. Invoke systemctl without a shell
  from the worker; the dedicated account receives systemd's broad unit-file management action.
- `services-manager/IR-003`: Serialize Watchdog policy reads and updates through
  the bounded worker. Services Manager writes only the dedicated policy directory,
  which Watchdog mounts read-only.
- `services-manager/IR-002`: Include the service in local build, deploy, test, and CI workflows.
- `services-manager/SR-003`: Run in a dedicated container as its mapped non-root host service account under a
  required container AppArmor profile that grants only its configuration, certificates, log, Watchdog policy
  directory, and systemd D-Bus communication.
