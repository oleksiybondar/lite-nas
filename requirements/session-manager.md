# Session Manager requirements

- `session-manager/FR-001`: List all loginctl sessions by authenticated NATS RPC, returning identity,
  seat, terminal, class, and the `show-session` properties used to distinguish graphical, SSH, local
  terminal, system manager, and unknown sessions.
- `session-manager/FR-002`: Expose terminate, lock, and unlock RPCs for any session ID, including sessions owned
  by other users.
- `session-manager/SR-001`: Require a valid LiteNAS access token carrying `lite-nas-security`, `admin`, or `sudo`
  role for every RPC, including list.
- `session-manager/SR-002`: Reject malformed JSON, unknown fields, oversized requests, invalid session IDs, and
  option-shaped operands before invoking loginctl.
- `session-manager/IR-001`: Run the image with the dedicated non-root host service UID and GID. Invoke
  image-local loginctl without a shell through a bounded worker queue. Host Polkit
  authorizes session control over the system bus.
- `session-manager/IR-002`: Include the service in local build, deploy, test, and CI workflows.
- `session-manager/SR-003`: Run as a dedicated service user under a required AppArmor profile that grants only its
  own configuration, certificates, and loginctl communication with host logind.
  The writable application log mount carries records to host logrotate and Log Analysis.
