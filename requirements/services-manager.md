# Services Manager requirements

- `services-manager/FR-001`: List loaded and installed systemd system service units by authenticated NATS RPC,
  returning unit name, load, active and substate, description, and enablement where available.
- `services-manager/FR-002`: Expose start, stop, restart, enable and disable RPCs for any syntactically valid
  system service unit.
- `services-manager/FR-003`: Expose authenticated Get and Update RPCs for the complete Watchdog target list.
  Update validates targets against the system service inventory, atomically persists desired runtime state,
  expected enablement, and per-service recovery in the host Watchdog config, and restarts Watchdog to apply a
  changed list.
- `services-manager/SR-001`: Require a valid LiteNAS access token carrying administrator-equivalent `admin` or
  `sudo` role for every RPC, including list.
- `services-manager/SR-002`: Reject malformed JSON, unknown fields, oversized requests, invalid unit names, and
  option-shaped operands before invoking systemctl.
- `services-manager/IR-001`: Use one dedicated service account, a bounded worker
  queue, and host authorization limited to the supported actions. Invoke systemctl
  without a shell; route enable/disable through the peer-UID-checked host helper.
- `services-manager/IR-003`: Serialize Watchdog configuration reads and updates
  through the bounded host-control worker. The socket helper accepts requests
  only from the mapped Services Manager UID and writes only the Watchdog config.
- `services-manager/IR-002`: Include the service in local build, deploy, test, and CI workflows.
- `services-manager/SR-003`: Run in a dedicated container as its mapped non-root host service account under a
  required container AppArmor profile that grants only its own configuration, certificates, log, unit-file helper
  socket, and systemd D-Bus communication.
