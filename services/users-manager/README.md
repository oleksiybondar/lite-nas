# Users Manager

Users Manager serves local host account inventory and mutations through five
NATS RPCs. The Web Gateway exposes them under `/api/users`; the admin panel
shows Accounts to administrators and security officers. Groups and system
accounts are read-only. New regular users receive a private primary group and
one of the operator, administrator, or security presets.

The container has a named non-root image default. Its systemd unit overrides
the runtime identity to host root and mounts host `/etc`, `/home`, PAM lockout
data, the CrackLib dictionary, and one log file. This is intentional host
privilege. The image includes the Go binary and host account utilities; it
does not load executable code from the host. The dedicated AppArmor profile
allows account database and home updates, including the narrow lock and atomic
replacement operations used for subordinate UID/GID mappings. Host PAM policy
files come from the `/etc` mount and use PAM modules installed in the image.

Before changing groups, resetting a password, or removing a user, the service
asks Auth Service to revoke that login's sessions. NATS permissions grant that
RPC publisher only to Users Manager. If revocation fails, the host mutation
does not run. Account creation calls host PAM after `useradd`; when PAM rejects
the password, the new account can remain in a partially configured state.
An administrator should inspect it before retrying. Removal retains the
user's home directory after changing its top-level ownership to root and
mode to `0700`, so a reused UID cannot traverse it.
Failures from host account utilities include their stderr in the service log;
passwords are handled separately by PAM and are not passed to those utilities.

Local development builds through `scripts/build-users-manager-binary.sh` and
deploys through `scripts/deploy-users-manager.sh` or `scripts/deploy-all.sh`.
The Debian package includes the image archive in the single LiteNAS package.
