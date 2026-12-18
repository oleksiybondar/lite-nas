# Developer setup

This repository keeps shared developer tooling configuration in `dev-configs/`.
Thin root-level config files are present so tools can discover their configs
without extra command-line flags.

## Required tools

### Developer tools

- Node.js and npm
- Go
- Git
- `shellcheck`
- Go-installed tools:
  - `actionlint`
  - `gofumpt`
  - `goimports`
  - `golangci-lint`
  - `shfmt`
- Node-installed tools:
  - Biome
  - Lefthook
  - jscpd
  - markdownlint-cli2

### Runtime dependencies

- NATS Server
- OpenSSL

## Install developer dependencies

Run:

```bash
sudo ./scripts/install-dev-dependencies.sh
```

The script is safe to re-run. It installs Node dependencies, Go tools, and
Lefthook Git hooks. On Debian/Ubuntu, it also installs missing base packages
with `apt-get`:

```bash
git nodejs npm golang-go shellcheck shfmt
```

Run the script with `sudo`. System packages are installed as root and
repo-local installs are run as the original sudo user.

Go-based developer tools are installed into the repo-local `.bin/` directory so
Git hooks and scripts can find consistent tool versions without relying on a
global Go bin path.

On macOS, install base tools with:

```bash
brew install node go shellcheck shfmt actionlint
```

## Install runtime dependencies

Run:

```bash
sudo ./scripts/install-runtime-dependencies.sh
```

The script is safe to re-run. On Debian/Ubuntu, it installs missing runtime
packages with `apt-get`:

```bash
docker.io openssl
```

On macOS, install runtime dependencies with:

```bash
brew install docker openssl
```

## Deploy runtime configs

Deploy repository-managed files from `configs/etc` into `/etc`:

```bash
sudo ./scripts/deploy-configs.sh
```

The deployment script merges INI service configs under `/etc/lite-nas`: values
already on the host remain in place, and new keys from repository templates are
added. Other matching files under `/etc` are copied as before. The script
normalizes permissions for LiteNAS-managed NATS config paths and restarts
affected services. It also deploys the LiteNAS logrotate policy at
`/etc/logrotate.d/lite-nas`, enables its daily timer, and configures a daily
host journal vacuum with a 50 MiB storage limit.
The root-owned [before-startup hook](before-startup.md) is preserved across
config deployments and runs before LiteNAS services start.

For validation without touching `/etc`, deploy to another target directory and
skip service restarts:

```bash
sudo ./scripts/deploy-configs.sh --target-dir /tmp/lite-nas-etc --no-restart
```

## Build the system-metrics binary

Build an installable Linux binary artifact for the local machine architecture:

```bash
./scripts/build-system-metrics-binary.sh
```

Override the output path when needed:

```bash
./scripts/build-system-metrics-binary.sh --output=/tmp/system-metrics
```

The default output path is:

```text
.build/system-metrics/linux-<arch>/system-metrics
```

## Build the system-metrics CLI binary

Build the read-only NATS client used to request the latest snapshot or the
snapshot history for the local machine architecture:

```bash
./scripts/build-system-metrics-cli-binary.sh
```

Override the output path when needed:

```bash
./scripts/build-system-metrics-cli-binary.sh --output=/tmp/system-metrics-cli
```

The default output path is:

```text
.build/system-metrics-cli/linux-<arch>/system-metrics-cli
```

The default client config template is deployed to:

```text
/etc/lite-nas/system-metrics-cli.conf
```

The deployed CLI config and `lite-nas-system-metrics-cli` transport client
certificate are readable by local users so the CLI can be run directly from a
normal shell. The deployment also initializes:

```text
/var/log/lite-nas/system-metrics-cli.log
```

Usage:

```bash
./.build/system-metrics-cli/linux-<arch>/system-metrics-cli
./.build/system-metrics-cli/linux-<arch>/system-metrics-cli --cpu
./.build/system-metrics-cli/linux-<arch>/system-metrics-cli --ram
./.build/system-metrics-cli/linux-<arch>/system-metrics-cli --history
```

## Deploy the system-metrics CLI app

Install the binary, deploy the client config, and prepare the LiteNAS
bootstrap prerequisites:

```bash
sudo ./scripts/deploy-system-metrics-cli.sh
```

Install an already-built binary instead of building during deployment:

```bash
sudo ./scripts/deploy-system-metrics-cli.sh --binary /tmp/system-metrics-cli
```

## Deploy the system-metrics service

Install the binary, deploy the service config, prepare the service account and
log file, install a hardened systemd unit, and start the service:

```bash
sudo ./scripts/deploy-system-metrics.sh
```

Install an already-built binary instead of building during deployment:

```bash
sudo ./scripts/deploy-system-metrics.sh --binary /tmp/system-metrics
```

To validate file installation and unit deployment without starting the service:

```bash
sudo ./scripts/deploy-system-metrics.sh --no-start
```

By default, the deployment uses:

- binary path `/usr/libexec/lite-nas/system-metrics`
- config path `/etc/lite-nas/system-metrics.conf`
- log path `/var/log/lite-nas/system-metrics.log`
- systemd service `lite-nas-system-metrics.service`
- runtime user `lite-nas-system-metrics`
- runtime group `lite-nas-system-metrics`
- supplementary config group `lite-nas`

The installed systemd unit is deployed under `/etc/systemd/system/` with the
repository-managed LiteNAS defaults.

## Build Debian packages

Build the current LiteNAS package set:

```bash
./scripts/package/build-all-debs.sh --version=0.4.0~alpha.1
```

This creates the main `lite-nas` package and a separate
`lite-nas-file-explorer` package. The latter contains the static app and its
Nginx location snippet. The main package requires the matching File Explorer
package, so both are installed together.

Build the native-architecture LiteNAS package directly when needed:

```bash
./scripts/package/build-lite-nas-deb.sh --version=0.4.0~alpha.1
./scripts/package/build-lite-nas-deb.sh --system-metrics-binary=/tmp/system-metrics --resources-monitor-binary=/tmp/resources-monitor
```

Build only the browser app assets:

```bash
./scripts/build-admin-panel.sh
```

By default this writes the Vite build output to `.build/admin-panel`. The
gateway deploy and package flows normalize that output into the flat static
asset layout served from `/usr/share/lite-nas/web-gateway/assets`.

The package output contains one native-architecture base package and one
architecture-independent File Explorer package:

- `lite-nas`: bootstrap/profile package that bundles the currently packaged
  LiteNAS services, CLIs, and web assets
- `lite-nas-file-explorer`: separately packaged Nginx-served File Explorer app

The `lite-nas` package:

- depends on `acl`, `aide`, `apparmor`, `libc6`, `libpam0g`, `logrotate`, `sudo`,
  `zfsutils-linux`, `openssl`, `systemd`, `ufw`, and `docker.io`.
  It conflicts with the host Nginx, Postfix, and NATS packages and runs
  LiteNAS images for those services. Nginx and Postfix use pinned upstream
  stable releases. The package includes their image archives
  so installation does not pull service images from a registry.
- installs the AIDE binary as a platform dependency, but LiteNAS does not
  initialize an AIDE database or use the distribution default AIDE config during
  package installation
- depends on `clamav`, `usbguard`, `ffmpeg`, `rsyslog`, and `libheif` support
  packages. ClamAV is also installed in the Antivirus image; the host package
  supplies the `clamav` identity, configuration, and signature directory
  mounted into its containers, while the host FreshClam daemon is disabled in
  favor of the container updater timer.
- shows a GPLv3 notice during installation
- explains that it applies a managed LiteNAS host profile
- asks whether LiteNAS may replace the local NATS configuration
- rotates or creates NATS certificates only when one or more expected files are missing or stale
- rotates or creates the auth token signing certificate when it is missing
- stores the shared transport CA under `/etc/lite-nas/certificates/transport/root-ca.crt`
- stores service NATS client certificates under
  `/etc/lite-nas/certificates/transport/<service>/`
- stores auth token signing material under `/etc/lite-nas/certificates/auth/`
- grants the `users` group read-only access to the packaged CLI configs and
  transport client certificates intended for normal-shell usage

The `lite-nas` package currently installs:

- `auth-service`
- `rbac-service`
- `system-logging-manager`
- `security-logging-manager`
- `system-email-notifier`
- `security-email-notifier`
- `network-metrics`
- `process-metrics`
- `disk-metrics`
- `service-metrics`
- `system-metrics`
- `zfs-metrics`
- `resources-monitor`
- `litenas-integrity`
- `system-logging-manager-cli`
- `security-logging-manager-cli`
- `system-metrics-cli`
- `network-metrics-cli`
- `zfs-metrics-cli`
- `lite-nas-file-service`
- `lite-nas-stream-service`
- `web-gateway`
- packaged `admin-panel` assets

File Service and Stream Service run from their packaged Docker images. Deploy
File Service locally with `sudo ./scripts/deploy-file-service.sh`; use
`--skip-bootstrap` when refreshing an already bootstrapped system. The image
contains both File Service and its `lite-nas-file-writer` helper; neither
executable is installed on the host. The helper performs user-scoped upload
stage creation, bounded writes, inspection, checksum, truncation, publication,
and cleanup through the service's narrow sudo and AppArmor policy. The writer's
command contract remains documented in `apps/file-writer/README.md` and
`apps/file-writer/requirements.md`. Stream Service is implemented in
`services/stream-service/` and its image includes the FFmpeg and HEIC decoding
tools required for media responses.

File Service listens on TCP 8082 on the private `lite-nas-http` bridge. Nginx includes its separate
`lite-nas-file-service.conf` snippet in the LiteNAS server blocks and exposes
`/f/` for content/file operations, `/d/` for explicit downloads, and `/ls/`
for directory listings. Stream Service is exposed at `/s/`. Internal service
calls use NATS. For example,
`/f/home/alice/photo.jpg` and `/d/home/alice/photo.jpg` map to
`/home/alice/photo.jpg`, and `/s/media/movie.avi` maps to `/media/movie.avi`;
RBAC checks the resolved host paths. File Service also provides public
`GET /ls/{absolute-path...}`, separately from the `/f/` file-operation mount.
For example, `/ls/abs/path?recursive&files-only` lists RBAC-authorized files
below host `/abs/path`. Successful responses contain JSON `files` and
`directories` arrays of absolute host paths; `files-only` returns an empty
`directories` array. Errors use a non-success HTTP status and JSON with an
`error` code.

File Service also supports `DELETE /f/{absolute-path...}` for authorized
regular files. It checks an explicit RBAC delete decision and rejects targets
inside protected system paths before changing the filesystem. Installed
protected roots include `/etc` and platform-critical runtime directories in
the packaged `filesystem.protected_paths` setting. Operators can edit that
list without rebuilding File Service.
The same `/etc/lite-nas/file-service.conf` file has separate
`filesystem.non_admin_denied_paths` and
`filesystem.all_denied_paths` lists, plus
`filesystem.read_roots` for additional non-admin storage roots and
`filesystem.known_path_directories` for traverse-only (`0771`) creation.
Entries in those lists can use a whole-component `*`, such as
`/home/*/.litenas`. Edit the file and restart File Service to apply policy
changes. Mode rules do not alter existing directories.
For a shared file under `/home/<user>/.litenas`, every ancestor, including
`/home/<user>`, must permit traversal by the intended readers. A known-path
directory permits traversal without listing its contents.
Directory and symbolic-link deletion are outside the initial scope.

File downloads use standard HTTP byte ranges. A regular browser download can
resume or seek when its client uses `Range`. A download manager could fetch
separate ranges concurrently (16 per file by default), then reassemble them
locally. That accelerated mode belongs in the client;
the service simply answers ordinary `HEAD` and `GET` requests. Strong ETags
keep all segments tied to the same file version if an upload replaces it while
the download is running. `/f/` uses inline headers for recognized PDFs/images
and attachment headers for other content; `/d/` always uses
`application/octet-stream` with attachment. Neither route redirects.

File Service supports ordinary browser/form uploads at `/f/upload`
with `multipart/form-data` and a separate resumable protocol for the
File Explorer app under `/f/proprietary/upload`. Resumable chunks default to
1 MiB and can be configured from 1 MiB through 16 MiB; the effective size is
saved per upload.
Concurrency is limited by a 60 MiB chunk-buffer budget in a 64 MiB tmpfs, with
4 MiB reserved for metadata working files. A failed chunk resumes from the last
committed offset; when buffers are full the service returns a retryable on-hold
response and the app probes `/f/proprietary/upload-window`. Both upload modes
create and write a user-owned `<destination>.upload` file in the destination
directory through `lite-nas-file-writer`, invoked as the verified Unix user
through restricted noninteractive sudo. Exclusive creation by the writer is
the Unix permission check; no preliminary `touch` is needed. After size and
SHA-256 verification and a fresh RBAC decision, the writer attempts the
final rename as the verified Unix user. A successful upload atomically replaces
an existing regular file; a failed rename leaves the old file intact and
triggers staged-file cleanup. Uploads and deletes are denied under configured
`filesystem.protected_paths`.

File Service and Stream Service run with host-mapped non-root identities. Their
unit-generated UID/GID environment files are backed up and regenerated when
restoring to a different host. File Service has a writable host-root bind for
its authorized, user-scoped file operations; Stream Service has a recursively
read-only host-root bind. The RBAC
service also uses `lite-nas-fs-rd` to inspect ACLs and metadata for these paths
while evaluating access decisions; it does not modify files.
`lite-nas-fs-rd` grants file read and directory read plus search/traverse in
provisioned file-backed storage
roots, with no write permission. Neither service has a general host write
group. System-critical paths are excluded, and existing content and new mounts
need read/search group/ACL provisioning. RBAC still decides each requesting
user's potential access. The user owns the completed file because the writer
creates and writes the stage under that identity; its group, mode, and ACL
become the final file's metadata even on overwrite. The previous file's
permissions and ACL are not copied. The writer has a separate enforce-mode
AppArmor profile. File Service's systemd unit retains only `CAP_SETUID` and
`CAP_SETGID` in its capability bounding set so its restricted `sudo -u` reader
and writer can become the RBAC-verified Unix user. Its AppArmor profile permits
those capabilities and the PAM configuration needed by sudo. If an authorized
download returns `read_failed`, inspect `journalctl -u lite-nas-file-service`
and AppArmor denials in `journalctl -k`; the HTTP error intentionally omits
command details. The current private-file reader uses fixed `/bin/cat` through
`sudo -u` and has the pathname replacement race recorded in
`services/file-service/requirements.md`.

The service exposes its authenticated Swagger UI at `/f/docs` and its OpenAPI
document at `/f/openapi.json` when `api_docs.enabled=true`. The packaged
configuration enables it; both routes still require authentication.
The standalone Moments host serves `/api/docs` and `/api/openapi.json`.
Stream Service serves `/s/docs` and `/s/openapi.json` on both hosts.

In the browser flow, the file mounts use the existing `lite-nas-at` access
cookie on the same HTTPS origin. The cookie is `Secure`, `HttpOnly`,
`SameSite=Lax`, and scoped to `/`; Nginx forwards it to the matching service,
which validates the token itself.

Install the single LiteNAS package with dependency resolution:

```bash
sudo ./scripts/package/install-lite-nas-deb.sh
```

For a package copied onto another host, use APT so it installs the package's
dependencies before running its maintainer scripts:

```bash
sudo apt install ./lite-nas_<version>_arm64.deb
```

The package declares runtime dependencies including `zfsutils-linux`,
`docker.io`, and `zstd`. NATS and Postfix run from bundled LiteNAS images.
Moments' caption and vector model
services run from versioned, compressed Docker images bundled in the package;
Python model runtimes are installed inside those images. Deployment also
removes known legacy Moments virtualenvs and schedules safe cleanup of old
Python system packages when APT confirms they are unused. `dpkg -i` unpacks the
package but does not resolve dependencies.

Lint a built package with:

```bash
./scripts/package/lint-lite-nas-deb.sh .build/packages/lite-nas_0.4.0_amd64.deb
```

## Rotate NATS certificates

Create or reuse the NATS root CA, rotate the NATS server certificate, rotate
client certificates, normalize certificate permissions, and restart NATS:

```bash
sudo ./scripts/rotate-nats-certificates.sh
```

By default, client certificates are generated for:

```text
lite-nas-system-metrics
lite-nas-zfs-metrics
lite-nas-zfs-metrics-cli
lite-nas-system-metrics-cli
lite-nas-sys-log-mgr
lite-nas-sec-log-mgr
lite-nas-sys-log-mgr-cli
lite-nas-sec-log-mgr-cli
lite-nas-web-gateway
lite-nas-auth-service
lite-nas-resources-monitor
lite-nas-rbac-service
```

Override the list with repeated `--user` options:

```bash
sudo ./scripts/rotate-nats-certificates.sh --user lite-nas-system-metrics --user lite-nas-other-service
```

The script stores NATS server CA and server certificate material under
`/etc/nats-server/certificates`, publishes the shared transport CA to
`/etc/lite-nas/certificates/transport/root-ca.crt`, and stores service client
certificate material under `/etc/lite-nas/certificates/transport/<service>/`.

## Rotate auth token certificates

Create or reuse the Ed25519 JWT signing key and certificate used by the auth
service and web gateway:

```bash
sudo ./scripts/rotate-auth-token-certificates.sh --if-missing
```

The script stores `token-signing.key` and `token-signing.crt` under
`/etc/lite-nas/certificates/auth/`. The private key is readable only by root;
the certificate is readable by the shared LiteNAS group so gateway services can
verify access tokens.

## Rotate a user password

Install `libpwquality-tools` if running from the checkout without the LiteNAS
package, then run:

```bash
sudo ./scripts/rotate-user-password.sh alice
```

The script generates a temporary password with `pwmake` using the host's
`/etc/security/pwquality.conf` settings, sets it through `chpasswd`, expires
it for the next login, and prints the username and password to the console.
Run it in a private terminal and give the password only to the intended user.
The installed package includes the script at
`/usr/libexec/lite-nas/scripts/rotate-user-password.sh`. After installing the
package or running `sudo ./scripts/deploy-lite-nas.sh` or
`sudo ./scripts/deploy-all.sh`, use the command from any directory:

```bash
sudo lite-nas-rotate-password test_user
```

## Git hooks

Install hooks manually when needed:

```bash
npx lefthook install
```

The pre-commit hook runs only on staged files. It auto-fixes when possible,
re-stages modified files, and fails the commit when issues remain.

## Manual formatting

Run all available formatters and safe autofixes:

```bash
./scripts/format/all.sh
```

Run individual formatters:

```bash
./scripts/format/markdown.sh
./scripts/format/js-ts.sh
./scripts/format/go.sh
./scripts/format/shell.sh
```

Markdown formatting uses `markdownlint-cli2 --fix`. It fixes only rules that
markdownlint can safely autofix; remaining findings still require manual edits.

## Manual linting

Run the full local CI static analysis suite:

```bash
./scripts/run-ci-checks.sh
```

This calls the same analysis scripts used by GitHub Actions. It expects local
developer dependencies to already be installed with
`./scripts/install-dev-dependencies.sh`.

Static analysis jobs validate repository-owned source files, templates, and
configuration files. They must not depend on LiteNAS already being installed on
the developer machine or CI runner. Checks that need real installed paths such
as `/usr/libexec/lite-nas/*`, `/etc/lite-nas/*`, or running services belong in
package install validation, post-install validation, or top-level system tests.

`./scripts/run-ci.sh` remains as a compatibility wrapper around
`./scripts/run-ci-checks.sh`.

Run the local CI build checks:

```bash
./scripts/run-ci-component-build-checks.sh
```

Run the local CI test and coverage checks:

```bash
./scripts/run-ci-test.sh
```

This includes admin-panel unit tests through `scripts/test-admin-panel.sh`.

Run Markdown analysis:

```bash
./scripts/ci/markdown-analysis.sh
```

Run JS/TS/JSON analysis:

```bash
./scripts/ci/js-ts-analysis.sh
```

Build or test the browser app directly:

```bash
./scripts/build-admin-panel.sh
./scripts/test-admin-panel.sh
```

Run Go analysis:

```bash
./scripts/ci/go-analysis.sh
```

Run shell analysis:

```bash
./scripts/ci/shell-analysis.sh
```

Run repo-wide Go duplication analysis:

```bash
./scripts/ci/go-duplication-analysis.sh
```

Run repo-wide shell duplication analysis:

```bash
./scripts/ci/bash-duplication-analysis.sh
```

## CI scripts

Reusable CI scripts live in `scripts/ci/`.

Analysis scripts are shared by local on-demand checks and GitHub Actions:

- `github-actions-analysis.sh`
- `markdown-analysis.sh`
- `shell-analysis.sh`
- `go-duplication-analysis.sh`
- `bash-duplication-analysis.sh`
- `js-ts-analysis.sh`
- `go-analysis.sh`

CI-specific dependency setup scripts are separate from local developer setup:

- `install-node-dependencies.sh`
- `install-github-actions-dependencies.sh`
- `install-shell-dependencies.sh`
- `install-go-dependencies.sh`
- `install-debian-packaging-dependencies.sh`
- `package-analysis.sh`

Shell scripts share logging helpers from `scripts/helpers/logger.sh`. Source
that helper relative to the script file, not the current working directory, so
scripts work from any launch path.

## CI static analysis

GitHub Actions runs separate static analysis jobs for Markdown, shell, Go
duplication, shell duplication, JS/TS, Go, and GitHub Actions workflows. Jobs
explicitly pass when no matching files or Go modules exist.

PR validation and the main package gate also run real JS/TS build and unit test
jobs for the admin-panel application.

CI workflow order:

1. `Static analysis` runs on pull requests and pushes to `main` or `master`.
2. `Main pipeline` runs only after `Static analysis` completes successfully on
   any branch.
3. `Release pipeline` runs only after `Main pipeline` completes successfully
   on `main`.

`Main pipeline` uploads the package-build inputs as short-lived workflow
artifacts, including the built `auth-service`, `rbac-service`,
`system-logging-manager`, `security-logging-manager`, `system-metrics`,
`system-logging-manager-cli`, `security-logging-manager-cli`,
`system-metrics-cli`, `web-gateway`, `resources-monitor`, and `admin-panel`
frontend assets. The downstream package job consumes those artifacts when
assembling the `.deb`.
GitHub Actions only supports whole-day retention values, so the workflow uses
the minimum supported retention of 1 day.

`Release pipeline` downloads those upstream binary artifacts by name, builds
the architecture-specific `lite-nas` package, validates that the package can be
installed in an Ubuntu container for the target architecture, and only then
uploads the `.deb` artifact.

GitHub only evaluates `workflow_run` workflows that already exist on the
default branch. When these workflow files are introduced for the first time in a
pull request, only `Static analysis` may appear until the PR is merged. After
that initial merge, future branches will use the full chained workflow order.

`Main pipeline` currently contains a manual approval gate. Configure the GitHub
environment `main-pipeline-approval` with required reviewers in repository
settings to make GitHub pause the job for approval. Without environment
protection rules, GitHub will run the stub without pausing.

Duplication policy:

- Repo-wide Go duplication is enforced by `jscpd`, which scans the repository
  as a single tree rather than respecting `go.mod` boundaries.
- Repo-wide shell duplication is enforced by `jscpd`.
- Go duplication is also enforced inside individual Go modules by
  `golangci-lint` using `dupl`.
- JS/TS duplication is enforced by `jscpd` in CI only.
- JS/TS duplication is not part of pre-commit hooks.
