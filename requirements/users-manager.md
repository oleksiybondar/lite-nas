# Users Manager Requirements

Users Manager owns account inventory and lifecycle. Auth Service owns login,
token issuance, and session revocation. Both use the shared Go PAM module and
the same host PAM configuration for password operations; Users Manager does
not authenticate credentials or issue tokens.

The browser UI is a separate `apps/users-manager` application mounted under
`/apps/users-manager/` by Nginx and embedded by the admin panel's Accounts
routes. It calls the existing `/api/users` routes in Web Gateway on the same
origin; it does not call NATS or the Users Manager service directly.

- `users-manager/FR-001`: Show host-local regular users, system users, and
  existing groups under Accounts in the admin panel. Administrators (`admin`
  or `sudo`) and security officers (`lite-nas-security`) may access the area;
  group records and system users are read-only.
- `users-manager/FR-002`: Create a regular local user with a private primary
  user group and a password set by host PAM. Presets add
  `lite-nas-operator` for User, `lite-nas-operator`, `admin`, and `sudo` for
  Administrator, and `lite-nas-operator` plus `lite-nas-security` for Security
  officer. Required groups must already exist.
- `users-manager/FR-003`: Allow an administrator or security officer to replace
  a regular local user's supplementary groups using only existing host groups.
  Do not change the primary group through this operation.
- `users-manager/FR-004`: Allow an administrator or security officer to change
  a regular local user's password through the shared Go PAM adapter and host
  password policy. Never log or echo passwords.
- `users-manager/FR-005`: Allow explicit removal of a regular local account,
  retaining its home directory under `/home` and protecting that directory
  with root ownership and mode `0700`. Reject root and system accounts.
- `users-manager/SR-001`: Validate HTTP DTOs with Huma, frontend payloads with
  Zod, and NATS RPC requests with `go-playground/validator/v10`. Validate
  command operands against the target account tools and invoke fixed binaries
  with separate arguments without a shell.
- `users-manager/SR-002`: Run one Go process in a systemd-managed Docker
  container using the LiteNAS base image. Keep a named non-root image default
  and document the root runtime exception needed for host PAM and account
  updates. Mount only required host paths and one writable log file. Use a
  dedicated AppArmor profile and keep Docker attached to the journal.
