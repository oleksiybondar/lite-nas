# Release Notes

This file tracks release-level changes for LiteNAS.

The working format and guidance are documented in
[docs/release-notes.md](docs/release-notes.md).

## 0.43.0 - 2026-11-23

### RL-0.43.0 Summary

- Advanced the LiteNAS package baseline from 0.42.0 to 0.43.0.
- Extended container deployment to selected notification, logging, metrics, and
  log-analysis services while preserving their host identities and state.

### RL-0.43.0 Platform

- Added LiteNAS images and systemd units for system and security email
  notification, system and security logging managers, Log Analysis, System
  Metrics, Network Metrics, and ZFS Metrics.
- Added configurable host filesystem prefixes and read-only `/dev`, `/proc`,
  and `/sys` mounts for containerized metrics services.
- Added dedicated host log directories, rsyslog forwarding, AppArmor access,
  backup coverage, and AIDE image refresh for the new containerized services.
- Bounded Ubuntu package download retries in the shared image build and deferred
  legacy host-package removal until the LiteNAS dpkg transaction completes.
- Documented daily file-log rotation and shared host journal retention with a
  50 MiB limit and daily vacuum.

## 0.42.0 - 2026-11-21

### RL-0.42.0 Summary

- Advanced the LiteNAS package baseline from 0.40.0 to 0.42.0.
- Moved NATS and Postfix into LiteNAS-built images while preserving their
  existing service names, configuration, state, and host identities.

### RL-0.42.0 Platform

- Added upstream stable Nginx 1.30.7, NATS 2.15.3, and Postfix 3.11.7
  to images with attached systemd units, AppArmor profiles, and backup coverage.
- Built Postfix from a checksum-pinned upstream source archive with TLS, Cyrus
  SASL, and hash database support to retain the existing relay configuration.
- Kept local SMTP delivery, relay authentication, aliases, queued mail, and the
  loopback TLS NATS broker through host mounts and numeric account mapping.
- Added dedicated file logs, rsyslog forwarding, explicit security event rules,
  and AIDE image refresh for both services.
- Removed host NATS and Postfix package dependencies and added a local migration
  installer. Named the shared base image's default unprivileged account.

## 0.40.0 - 2026-11-21

### RL-0.40.0 Summary

- Advanced the LiteNAS package baseline from 0.39.0 to 0.40.0.
- Moved Nginx from the host package to a LiteNAS-built Docker image.

### RL-0.40.0 Platform

- Added the Nginx container unit, dedicated non-root host identity, AppArmor
  profile, configuration and certificate mounts, and local installation script.
- Added Nginx access and error log forwarding, explicit access-denial analysis,
  backup coverage, and Docker image AIDE refresh after image loading.
- Removed host Nginx dependencies from LiteNAS packages and updated the
  dependent deployment and reload flows.
- Rotated and truncated host application logs daily with seven days of
  archives, and added a daily host journal vacuum with a 30 MiB limit.

## 0.39.0 - 2026-11-21

### RL-0.39.0 Summary

- Advanced the LiteNAS package baseline from 0.34.0 to 0.39.0.
- Added Users Manager for host account inventory, creation, group and password
  changes, and removal, with a separate Accounts UI and Web Gateway API.
- Moved Auth Service into a confined Docker image while retaining host PAM for
  authentication and its password change flow.

### RL-0.39.0 Platform

- Shared Go PAM code between Auth Service and Users Manager and added Docker,
  systemd, AppArmor, deployment, and package wiring for the new service and UI.

## 0.34.0 - 2026-11-20

### RL-0.34.0 Summary

- Advanced the LiteNAS package baseline from 0.29.0 to 0.34.0.

## 0.25.0 - 2026-11-17

### RL-0.25.0 Summary

- Split Moments media metadata extraction into a grant-scoped NATS processor and
  moved the Go services into confined containers.

### RL-0.25.0 Changed

- Added the shared Go file transfer package for bounded, metadata-first NATS
  reads. File Service retains authorization, while Moments handles location
  enrichment and database publication.
- Moved Moments API and media processing into service images built on the
  internal Ubuntu 26.04 Go base. Deployment removes the legacy host binary.

### RL-0.25.0 Platform

- Added non-root container identities, systemd service sandboxing, dedicated
  AppArmor profiles, and package-derived Docker service tags.
- Bumped the Debian package version to 0.25.0.

## 0.21.0 - 2026-11-11

### RL-0.21.0 Summary

- Expanded monitoring to include hardware sensor readings and added automated
  CPU safety responses to configured operating conditions.

### RL-0.21.0 Added

- Added Sensor Monitor to discover and publish sensor snapshots and retained
  history, including human-readable sensor names and a sensor dashboard in the
  admin panel.
- Added sensor-based resource alert rules, including CPU temperature and
  supply-voltage monitoring.
- Added Operational Safety Automation with configurable staged CPU caps,
  operator task and rule controls, and auditable safety actions.

### RL-0.21.0 Platform

- Added service configs, systemd units, deployment and build flows, API routes,
  and backup coverage for sensor monitoring and operational safety automation.
- Updated the Debian base package version to 0.21.0.

## 0.4.1 - 2026-10-30

### RL-0.4.1 Summary

- Expanded File Service AppArmor access for mounted storage trees, including
  ZFS mount points and `/mnt` and `/media`, while denying writes to protected
  system paths.

## 0.4.0 - 2026-10-28

### RL-0.4.0 Summary

- Aligned the release baseline with the implemented media, security, file,
  monitoring, and browser functionality in the repository.

### RL-0.4.0 Added

- Added Moments gallery metadata, sharing, scan, tagging, and thumbnail routes,
  with a browser gallery and Stream Service media delivery.
- Added Log Analysis, Mount Monitor, Antivirus, System Service Monitor, Service
  Watchdog, and LiteNAS Integrity service implementations and their contracts.
- Added readable producer-owned alert IDs for mount, service availability,
  authentication, and antivirus events.

### RL-0.4.0 Changed

- Updated project requirements and operator documentation to reflect current
  service boundaries and removed stale implementation handoffs.
- Updated the Debian base package version and local Go shared-module dependency
  references to 0.4.0.

### RL-0.4.0 Notes

- Event counters follow the resources monitor's volatile startup-time seed.
  Mount alerts created before a Mount Monitor restart cannot be correlated for
  later normalization by the restarted monitor.
- Historical release entries below describe their own release snapshots.

## 0.3.0 - 2026-10-23

### RL-0.3.0 Summary

- Added a separately served File Explorer and connected the admin panel to
  user-owned profile files. This release turns the earlier File Service and
  file-writer foundations into browser-facing file and preference workflows.

### RL-0.3.0 Added

- Added File Explorer browsing with a metadata grid, one or two panels, hidden
  file controls, and image, PDF, media, Markdown, and highlighted text previews.
- Added shared upload UI, folder creation, copy, move, delete, typed
  confirmation, and a queue that resumes display of server jobs after reload.
- Added fixed authenticated File Service routes for `ui.json`,
  `admin-panel.json`, and PNG/JPEG `avatar.image` under each user's `.lite-nas`
  directory. Another authenticated user may read the fixed avatar path.
- Added shared TypeScript profile transport and validation, avatar and
  appearance controls, and monitoring and process polling settings cards for
  reuse by later applications.
- Added an Applications area with an embedded File Explorer, plus whole-card
  navigation from Applications and the admin dashboard.

### RL-0.3.0 Changed

- Admin appearance and monitoring settings now load authenticated files first,
  mirror valid values to local storage, and use local values when files are
  unavailable. The shared `ui.json` carries the preferred light or dark mode;
  `admin-panel.json` carries admin-specific theme and polling settings.
- File Explorer now reads the shared preferred mode through File Service and
  uses the same local browser fallback.
- File Service creates the profile directory as the verified Unix user, and
  file-writer can publish the fixed avatar with mode `0644`.

### RL-0.3.0 Fixed

- Aligned File Service's restricted sudoers rule with its validated `mkdir -m`
  invocation so a first profile write can create `.lite-nas`.
- Profile save errors now expose the File Service HTTP status in the admin UI,
  and directory setup failures are logged by File Service.

### RL-0.3.0 Platform

- Added the Nginx File Explorer mount and separate static-asset package to
  local build, deployment, and package workflows. Both Debian packages use
  the `0.3.0` base version.
- Added local Vite `/f/` proxies for admin panel and File Explorer development,
  preserving the browser Host for File Service's same-origin checks.

### RL-0.3.0 Notes

- Moments is not included in this release. The shared profile and settings
  packages provide the browser contract for its later implementation.

## 0.2.5 - File writer application

### RL-0.2.5 Summary

- Added the packaged `lite-nas-file-writer` command for user-owned upload
  staging. File Service integration is still planned; the command does not
  expose an HTTP endpoint or authorize uploads on its own.

### RL-0.2.5 Added

- Added exclusive stage creation, bounded writes, identity and size inspection,
  SHA-256 checksums, recovery truncation, publication, and cleanup through a
  JSON CLI contract.
- Added a dedicated AppArmor profile, restricted sudoers rule, local build and
  deploy scripts, Go unit tests, and installed-system CLI tests.

### RL-0.2.5 Platform

- Included the writer binary, `/usr/bin` convenience symlink, profile, and
  sudoers rule in the single LiteNAS package and deployment flows.
- Added writer builds and tests to local and CI checks for supported Linux
  architectures.

### RL-0.2.5 Notes

- File Service must supply the verified non-root identity, enforce RBAC and
  path policy, and control concurrent changes to upload directories before it
  can use this writer for end-to-end uploads. Additional ZFS write roots also
  require an AppArmor local include and profile reload.

## 0.2.1 - Email notification delivery

### RL-0.2.1 Summary

- Extends the monitoring and alerting slice with two packaged email notifier
  services, local Postfix delivery, HTML email templates, and relay-ready
  outbound mail configuration. The release keeps the notification model
  infrastructure-first: alert producers and logging managers stay intact while
  email delivery becomes an additional consumer path.

### RL-0.2.1 Added

- Added `system-email-notifier` and `security-email-notifier` services as
  dedicated alert email consumers for the system and security domains.
- Added shared Go email-notifier runtime support for alert subscription
  handling, HTML template rendering, and SMTP delivery to local Postfix.
- Added packaged HTML alert templates and notifier-specific config sections for
  email recipients and local SMTP handoff.
- Added operator documentation for notifier setup, relay configuration, CLI
  testing, and Postfix capture-mode testing.

### RL-0.2.1 Changed

- Extended the alert payload contract with optional notifier-facing `message`
  and `trigger_value` fields without changing existing logging-manager storage
  behavior.
- Changed `resources-monitor` alert creation so notifier-relevant message and
  trigger-value context is included in published alert payloads.
- Changed email templates to use backend-provided severity colors, inline
  email-safe styling, and dark-mode compatibility hints for better mail-client
  behavior.

### RL-0.2.1 Platform

- Expanded package and local deploy flows to include notifier binaries,
  templates, configs, systemd units, NATS identities, and AppArmor coverage.
- Added managed Postfix runtime wiring, including local-only SMTP, capture-mode
  testing support, and relay authentication support through a preserved
  machine-local `/etc/postfix/postfix.d/authentication.conf`.
- Extended runtime permission normalization so notifier templates and Postfix
  relay secret material are installed with stable ownership and restrictive
  modes.

### RL-0.2.1 Notes

- Real external delivery depends on an operator-configured authenticated relay
  such as Mailgun, SES, or another SMTP provider.
- Relay credentials remain outside the repository and are intentionally not
  shipped as package content.

## 0.2.0 - Authenticated monitoring and alerting

### RL-0.2.0 Summary

- Extends the platform skeleton into a fuller monitoring and alerting slice
  with RBAC-backed roles, authenticated internal service calls, stateful alert
  consumption, and end-to-end resource alert generation from system and ZFS
  metrics.

### RL-0.2.0 Added

- Added `rbac-service` as the internal authorization decision point for role
  lookup and capability checks.
- Added service-to-service token login and refresh flows in `auth-service`.
- Added `zfs-metrics` as a ZFS snapshot producer with event and RPC contracts.
- Added `resources-monitor` as a rule-based alert source for system and ZFS
  metric events.
- Added `system-logging-manager`, `security-logging-manager`, and their CLI
  surfaces to the packaged runtime path.

### RL-0.2.0 Changed

- Changed logging-manager runtime boundaries to validate access tokens and
  enforce subject-level role policy before applying writes or state changes.
- Changed auth token issuance to resolve role context through `rbac-service`
  for both user and service principals.
- Changed the effective monitoring path from isolated metrics reporting into a
  complete alert lifecycle flow ending in stateful logging-manager consumers.
- Clarified the split between system and security logging-manager domains as an
  intentional architecture boundary rather than an accidental duplication.

### RL-0.2.0 Platform

- Expanded package build and runtime deployment to include the new RBAC,
  logging-manager, and resources-monitor components.
- Expanded managed transport-certificate coverage and deploy flows for the new
  service and CLI identities.
- Increased the value of existing system-level CLI checks because the same
  simple assertions now transit deeper integration paths across permissions,
  service authentication, RBAC, and manager authorization.

### RL-0.2.0 Notes

- The current operational priority is CLI-first resource monitoring and
  condition-change alerting for a home-lab deployment.
- Security-monitoring producers and richer UI alert consumers remain follow-up
  work on top of the current infrastructure.

## 0.1.1 - Platform web skeleton

### RL-0.1.1 Summary

- Extends the platform skeleton with a web-facing slice, packaged admin-panel
  assets, auth gateway integration, and CI/CD routines that make the repository
  ready for product-focused work in later branches.

### RL-0.1.1 Added

- Added `web-gateway` as the browser-facing HTTP boundary for static frontend
  assets and browser API adaptation.
- Added `auth-service` as the PAM-backed authentication authority behind the
  internal NATS boundary.
- Added `admin-panel` as a Vite + React + TypeScript browser application with
  provider, context, hook, route, alias, and theme structure.
- Added `scripts/build-admin-panel.sh` and shared admin-panel asset helpers for
  reproducible frontend build and deployment handoff.

### RL-0.1.1 Changed

- Changed web-gateway deployment to install built admin-panel assets from
  `.build/admin-panel` into `/usr/share/lite-nas/web-gateway/assets`.
- Changed Debian packaging to build, validate, include, and install admin-panel
  artifacts as the web-gateway static asset source.
- Changed CI/developer Node setup and build flows so the app-local frontend
  dependencies and admin-panel build participate in the repository workflow.
- Changed PR validation and the main package gate to run real JS/TS build and
  unit test jobs for the admin-panel application instead of placeholder lanes.
- Changed PR and main package assembly to consume an explicit admin-panel asset
  artifact so Debian packages use the same built web assets produced by CI.
- Changed browser-facing auth refresh and logout behavior to use the
  HTTP-only refresh-token cookie instead of request-body refresh-token fields,
  matching the gateway's BFF session boundary.
- Changed web-gateway routing so JSON API endpoints live under `/api` while
  non-API browser navigation paths serve the packaged SPA `index.html`.
- Changed the admin-panel Vite development proxy to forward `/api` to the
  gateway target while leaving other paths to the SPA fallback.
- Added the admin-panel `useAuth` context/provider for BFF startup session
  detection, themed authentication loading state, a login route target, and
  sequential `/api/auth/me` then `/api/auth/refresh` handling for `401`
  responses.
- Added admin-panel requirements for BFF cookie auth, auth-state detection, and
  token-free browser JavaScript behavior.
- Clarified that cookie-based BFF auth remains usable by non-browser clients
  through normal cookie-jar handling.
- Changed JS/TS analysis and formatting exclusions to ignore generated output
  and nested dependency directories while still checking source files.

### RL-0.1.1 Platform

- The skeleton now includes multiple microservices communicating over NATS,
  a browser-facing gateway, a browser app shell, deployment scripts, Debian
  packaging, and CI/CD validation for the current platform slice.
- Admin-panel Vite output is built into `.build/admin-panel` and normalized
  into the gateway-owned static asset layout during deploy and package assembly.
- Added repo-wide duplication enforcement for Go and shell code, including
  cross-module detection instead of relying only on per-module checks.
- Added JS/TS duplication enforcement for frontend source.
- Established a repository testing discipline that moves repeated setup into
  shared `testutil`, subproject-local `testutil`, and package-local fixtures
  rather than allowing test-only duplication to accumulate.

### RL-0.1.1 Notes

- This release is still expected to be low direct business value and high
  platform-completion value.
- The practical outcome is that future branches can start actual LiteNAS
  product development on top of an already wired service, gateway, frontend,
  packaging, deployment, and CI/CD skeleton.

## 0.1.0 - Initial platform skeleton

### RL-0.1.0 Summary

- Establish the first reproducible LiteNAS platform slice with a minimal
  service, a minimal CLI app, shared communication/runtime foundations, and
  packageable installation flow.

### RL-0.1.0 Added

- Added the `system-metrics` service as the first platform-seeding backend
  service.
- Added the `system-metrics-cli` app as the first platform-seeding consumer
  application.
- Added shared Go modules for messaging, logging, configuration, metrics, and
  related runtime support.

### RL-0.1.0 Changed

- Wired service-to-app communication over NATS as the first internal platform
  communication path.
- Established repository structure and construction patterns for services,
  apps, and shared modules.

### RL-0.1.0 Platform

- Added reproducible Debian packaging, deployment, runtime configuration, and
  install validation so setup no longer depends on local scripts, ad hoc
  commands, or manual host tweaks.
- Added CI/CD validation for analysis, build, test, packaging, and package
  installability.

### RL-0.1.0 Notes

- This release has intentionally modest direct business value.
- Its primary value is to establish the initial LiteNAS platform skeleton so
  later work can focus more on product behavior than infrastructure bootstrapping.
