# Agent Instructions

These instructions apply to all AI agents working in this repository, including
CLI-based agents and IDE-integrated agents.

## Instruction Precedence

Repository-level instructions in this file apply by default across the whole
monorepo.

For each subproject, such as an app, service, or shared component library, a
more specific `AGENTS.md` within that subproject should also be used when it is
available.

When both this repository-level file and a subproject-level `AGENTS.md` apply:

- agents must follow both when the instructions are compatible
- the subproject-level `AGENTS.md` takes precedence when the instructions
  conflict

## Critical Working Rules

These rules are mandatory and should be treated as the highest-priority
repository working style after explicit user instructions.

- Never guess API contracts, interfaces, DTO shapes, route behavior, provider
  contracts, or similar integration boundaries. If the contract is not already
  clear from user instructions or existing code, ask the user before
  implementing it.
- Do not add artificial entities, states, abstractions, hooks, providers,
  helpers, files, or architectural layers that the user did not ask for and
  that are not clearly required by existing code.
- Prefer direct, reviewable, human-readable code first. Static-analysis
  compliance matters, but do not spend time optimizing, abstracting, or shaping
  code primarily to satisfy tooling before the user has reviewed and accepted
  the design.
- Keep initial implementations close to the requested behavior. Make the
  smallest coherent change that lets the user review the intended direction
  before expanding the solution.
- If a design choice is uncertain, stop and ask a focused question instead of
  filling the gap with assumptions.
- Do not add lint, type-check, or other tool suppression/ignore statements to
  silence a failing check unless the user explicitly asks for that. Fix the
  underlying code or configuration issue instead.

## Language and Configuration Boundaries

- Treat implementation language as an architectural signal: contributors,
  reviewers, and maintainers should be able to recognize a component's role
  from the language and project structure.
- Use Go for LiteNAS services and runtime control logic. Use Python for
  top-level HyperionTF system tests and local AI/model implementations. Keep
  unit and contract tests in the implementation's native test tooling, such as
  Go tests for Go modules and TypeScript tests for TypeScript apps.
- Use Bash for local build/deployment orchestration and Debian post-install
  orchestration. Keep application behavior out of deployment scripts.
- Do not add other production-language exceptions without explicit design
  approval and documentation; an existing exception is not precedent for a
  new one.
- Prefer INI for conventional sectioned application configuration and JSON for
  nested, rule-oriented, or otherwise structured configuration. Preserve
  established formats at existing boundaries and validate parsed values
  against the owning component's contract.

## Authorization and Defense in Depth

- Treat application RBAC and Unix authorization as separate, cumulative
  checks. RBAC approval does not grant filesystem, device, or socket access
  that the process's effective Unix identity lacks.
- Unix checks use the UID, primary and supplementary groups, and ACLs of the
  process actually performing the operation. Do not assume a service process
  inherits the logged-in caller's Unix permissions; make any delegation
  explicit and narrowly scoped.
- Use independent controls for their distinct purposes: container namespaces,
  mounts, capabilities, and resource controls; systemd service confinement and
  limits; AppArmor mandatory access control; and Polkit authorization for
  specific privileged system-bus operations. These controls are complementary
  layers, not a strict ranking. Containers share the host kernel and are not
  physical isolation.
- Verify which systemd restrictions apply to a Docker-launched process rather
  than assuming the Docker client's unit sandbox automatically confines the
  container.
- Treat security and operational automation as a response/mitigation layer,
  not a replacement for preventive controls. Constrain, authorize, and log
  automated actions.

## Containerized Service Identity

- Preserve dedicated host service accounts and host ACLs when containerizing a
  service. Give the service image a named, non-root default account, and run the
  container with the host account's numeric UID and primary GID using
  `--user=UID:GID`. A fixed image UID may differ from the host UID.
- Resolve required supplementary host groups to numeric GIDs and pass each one
  with `--group-add=GID`. Do not grant groups merely because the host account
  belongs to them; grant those required for the container's mounted resources.
- Keep image account names separate from host-assigned numeric IDs. Validate
  that Docker user namespace settings preserve the intended host ACL mapping.
  Use `--userns host` for services whose numeric runtime IDs must match host
  bind-mount ownership and ACLs, and document that isolation tradeoff.
  Record exceptions that require root, host namespaces, or elevated capabilities
  in `docs/docker.md`.
- Treat `lite-nas/lite-nas-base` as Stage 0, optional reusable image layers as
  intermediate stages, and the final service image as the deployable artifact.
  Cleanup targets are disposable build containers/cache and obsolete images
  only after confirming they are not needed by a package, running unit, or
  rollback; preserve deployable images and host data/configuration.
- Do not use systemd `%U` as the service UID in a system unit; it resolves to
  the systemd manager's UID. Do not add ordinary service accounts to the host
  `docker` group merely to run the Docker CLI; its socket grants broad host
  control. Keep launcher identity and container process identity explicit.
- Generate a host environment file for every Dockerized application from its
  actual host service-account UID and primary GID, plus only required
  supplementary GIDs. Reference the file from the systemd unit, include it in
  backup/restore specifications, and regenerate host-specific mappings before
  starting after a cross-host restore. Run non-root by default; document any
  root runtime exception and its concrete requirement and compensating
  confinement.
- Put containerized application code and runtime dependencies in the image,
  using `lite-nas/lite-nas-base` for compatible services. Do not bind-mount the
  application executable from the host. Document required base-image exceptions.
- Keep the application in the foreground. An entrypoint script must `exec` the
  application so signals and exit status propagate. Run Docker attached under
  systemd, without `-i`, `-t`, or daemonizing the application; keep stdout and
  stderr available to the unit journal.
- Format long Docker `ExecStart=` commands with systemd `\` continuations.
  Keep Docker options before the image reference and application arguments
  after it; direct entrypoints need no extra arguments unless the app requires
  them.
- Containers share the host kernel and do not have independent `dmesg`,
  journald, or audit logs by default. Do not mount the host's whole `/var/log`,
  `/dev/kmsg`, or journal into a container to create per-container system logs.
  Ingest host kernel records once through host rsyslog; use tagged application
  logs and container-specific Log Analysis rules for service-originated
  security events. `/var/log/container-logs/<container>/` is a legacy log
  migration/rotation path, not the current destination for container logs.
- For a LiteNAS application that writes logs to files, use an individual host
  file at `/var/log/lite-nas/<service>.log` mounted at
  `/var/log/<service>.log` in the container. Create the file with the runtime
  account's ownership (root for documented exceptions), validate it is regular,
  and repair ownership and mode on upgrades. Grant only the required log paths
  in AppArmor. Keep stdout and stderr attached to the systemd journal as well.
- For every LiteNAS application, verify its file logs are covered by the host
  `/etc/logrotate.d/lite-nas` policy (currently daily rotation with seven
  retained archives); add or adjust a rule if the log path is not matched.
  Journal retention is shared at host level: ensure journald's 50 MiB storage
  limits and the daily host journal-vacuum service/timer are installed,
  enabled, and covered by backup/restore. Do not add a per-container vacuum
  job or describe the host journal limit as an independent per-container quota.
- Log handled service and RPC failures through the application logger without
  recording request bodies or credentials. A caller-visible error response does
  not itself create a host log entry.
- For every new Docker service, add its host log file as an `imfile` input in
  `configs/etc/rsyslog.d/30-lite-nas-log-analysis.conf`, forward its exact
  container name, allow rsyslog to read only that file in its AppArmor include,
  and grant the `syslog` account read ACL on deployment. Add a matching
  container-specific source and rules under
  `configs/etc/lite-nas/log-analysis/rules.d` as a dedicated drop-in for each
  containerized application. Include the drop-in in backup/restore coverage.
  Verify security events are actually logged; do not classify all service
  errors as security incidents.
- Include every new Docker image in the host AIDE image-content policy. Keep
  containerd blobs covered by the AIDE drop-in, and refresh the generated
  classic `overlay2` image-layer rules after image loads or builds. Verify that
  the resulting rules select image content without selecting container
  writable layers. Leave baseline acceptance to the operator.
- Follow the "Adding another Dockerized service" steps in `docs/docker.md`
  when adding or migrating an image; update its mount inventory and privilege
  explanation with the unit, deploy, AppArmor, and backup changes.

## Go Service Workers and Messaging

- Deploy each Go service as one OS process. Run independently scheduled work as
  goroutine workers in that process, using `lite-nas/shared/workers` for its
  existing lifecycle and polling primitives. Connect independent workers with
  typed, bounded Go channels. Ordinary synchronous calls within a worker are
  appropriate for parsing, validation, and state evaluation.
- Use `lite-nas/shared/messaging` for communication between processes. Bridge
  NATS subscriptions into local worker channels with a validated handler, and
  have an outbound worker consume typed intents before calling the shared
  messaging client. The existing example is
  `shared/go/emailnotifier/subscription.go`; there is no general shared NATS
  channel adapter today. Add shared adapter code only for demonstrated reuse.
- Specify the owner, producer, consumer, capacity, and close policy for each
  channel. One channel with multiple receivers is a work queue, not broadcast;
  explicitly send a copy to each destination when all consumers need an event.
  Bound queues and define backpressure and cancellation at every send. Do not
  silently discard security observations or effects. Route errors to an
  observable, handled path. On shutdown, stop producers, finish or explicitly
  account for pending effects, then drain NATS where possible. Only a producer
  that owns a channel may close it; do not close a channel while a NATS callback
  can still send to it.
- Construct compiled Log Analysis plugin types and all configured instances at
  startup. Inject the initialized instance collection into listener/dispatcher
  workers. Listeners must not load code, resolve constructors, or create plugin
  instances. Detection plugins use the shared table-driven FSM package. Inspect current
  contracts before adding abstractions.

## Git and Repository Operations

Agents may:

- Read repository state with commands such as `git status`, `git diff`,
  `git log`, and `git show`.
- Create, edit, and delete files as required by an explicit user request.
- Stage files with `git add` when preparing or inspecting the agent's own
  changes.
- Create a pull request only when there is already an appropriate pushed branch
  or pushed state available.

Agents must not:

- Create commits.
- Amend commits.
- Create tags.
- Push branches, tags, or commits.
- Force-push.
- Stage unrelated user changes.
- Run destructive Git commands such as `git reset --hard`, `git checkout --`,
  `git clean`, or equivalent history/worktree rewriting commands unless the
  user explicitly requests that exact operation.
- Push a branch only for the purpose of opening a pull request.

If a pull request would require pushing local changes first, do not create the
pull request. Instead, explain that a PR can be created after the user pushes the
branch or otherwise provides a pushed source branch.

## Change Handling

- Keep edits focused on the user's request.
- Preserve user changes already present in the worktree.
- Do not revert unrelated files.
- Report validation performed and any commands that could not be run.
- Validate every user-facing or service-facing input boundary before doing
  further message processing or invoking business logic.
- Before adding or changing an external command invocation, review whether it
  invokes a shell and whether any executable or argument is influenced by
  external input. Pass arguments separately without a shell. Validate each
  variable argument against the invoked program's specific operand and option
  rules before execution, and use an end-of-options delimiter where supported.
  Do not rely on shell-character filtering or argument counts as validation;
  test option-shaped and malformed inputs for commands that accept them.
- Use Huma DTO validation for HTTP and HTTPS routes. Use
  `go-playground/validator/v10` by default for non-HTTP Go boundaries such as
  CLI inputs, NATS RPC handlers, NATS subscription handlers, and other
  transport/message handlers.
- Use Zod by default for frontend runtime input validation. Keep schemas outside
  React components where practical so forms, providers, and API actions can reuse
  the same rules.
- Do not treat TypeScript DTO types as runtime validation. Validate submitted
  frontend payloads before sending requests from context/provider/API layers,
  even when forms also show user-facing validation messages.
- Keep validation at the adapter boundary and pass validated plain values or
  service-owned request structs into lower-level services.
- When tests repeat the same setup within a package, prefer package-local
  fixtures and helper files instead of copying the setup into each test.
- Keep each unit test to one verification point and one assertion. Use
  separate parameterized cases when checking several inputs against the same
  rule, and move shared preparation and expected successful actions into
  fixtures or `must...` helpers.
- Treat test duplication as repository-wide maintenance debt, not as a
  package-local issue only. Reuse that crosses Go module boundaries should move
  into shared test helpers instead of being copied.
- In tests, prefer `must...` helpers not only for object construction but also
  for controlled helper-driven actions that are expected to succeed, such as
  invoking registered handlers or executing fixture flows. Keep inline error
  assertions only for expected failure behavior.
- Treat top-level `tests/` as system-level HyperionTF tests for an installed or
  running LiteNAS system, not as service-local unit or contract tests.
- Keep top-level system tests grouped under `tests/infra`, `tests/cli`,
  `tests/api`, and `tests/ui`. Use exactly one matching category marker on
  every system test, and add service/app domain markers where applicable.
- Store HyperionTF UI page objects under `tests/ui/page_objects`, and keep UI
  test suites under `tests/ui`.
- Model UI page-object composition as a hierarchy that follows the real
  implementation and naming, while favoring user-facing layers over strict
  React or DOM mirroring. Pages should expose top-level regions and widgets;
  widgets should expose their own child elements and nested widgets. Avoid flat
  page objects that list every descendant as a direct page member.
- Keep pages, navigation bars, sidebars, menus, forms, and meaningful widgets;
  omit structural wrappers that do not own reusable user interactions.
- Treat UI page objects as reusable domain-facing test support, not just
  locator assemblies. Put repeated page or widget interactions on the owning
  page object so tests describe user workflows instead of duplicating low-level
  click, fill, and wait sequences.
- Every UI page object class, decorated page-object member, and public or
  private page-object method must have a docstring describing the modeled UI
  role, composition relationship, interaction contract, preconditions, and side
  effects where relevant.
- In HyperionTF page objects, decorated members may return locators in source
  code while being annotated as the runtime element, elements collection,
  widget, widgets collection, or specific widget class exposed by the
  decorator. This is the only accepted system-test reason to temporarily
  disable static-analysis type checks; keep such ignores narrow and local to
  the affected decorated member.
- Give every system test a docstring with preparation, action, and expected
  result. HyperionTF uses the docstring as the HTML report test case.
- Keep each system test focused on one verification point. Use parametrization,
  fixtures, helpers, or shared test-case steps instead of asserting unrelated
  outcomes or duplicating setup.

## TypeScript Application Languages

- Support English (`en`), Ukrainian (`uk`), and Danish (`da`) in every TypeScript
  app. English is the default.
- Use the shared `@lite-nas/language` package, its `LanguageProvider`, and its
  static JSON dictionaries under `shared/ts/language/locales`. Add matching
  keys and real translations to all three dictionaries when adding or changing
  user-facing text. Resolve labels through `useLanguage().getLabel("section.key")`.
- Localize all visible application text, including navigation, forms, dialogs,
  validation feedback, errors, empty and loading states, tooltips, and
  accessibility labels. Keep brand names and technical identifiers unchanged
  where translation would alter their meaning.
- Give each app a visible `LanguageSelector` where users can reach it before
  sign-in and after sign-in. Use the shared browser preference before
  authentication. After authentication, load `preferredLanguage` from the
  existing `/f/profile/ui` document when present; otherwise keep the language
  selected on the login screen or stored in the browser. Save authenticated
  changes to that document without dropping `preferredMode`.
- Validate language values at storage and profile boundaries with the shared
  schema. Test the default, switching, stored user preference, and missing-file
  fallback for a new app's integration.

## Frontend Browser Compatibility

- Frontend apps must work in Firefox, Chrome, Safari, and Microsoft Edge.
- When implementing or changing frontend behavior, account for browser-specific
  differences in CSS layout, media playback, fullscreen behavior, input events,
  and web APIs. Prefer standards-based features and feature detection over
  browser-name assumptions or unsupported APIs.
- Check responsive layouts and interactive behavior in the target browsers
  when a change uses browser-sensitive features. Include Safari/WebKit and
  Firefox behavior in particular when relying on flex sizing, viewport units,
  media formats, or fullscreen APIs.

## Tooling Conventions

- Use existing scripts and configs where available.
- Prefer `./scripts/install-dev-dependencies.sh` for local developer tooling.
- Prefer `./scripts/run-ci-checks.sh` for the full local static-analysis check.
- Prefer scripts under `scripts/ci/` for CI-equivalent checks.
- Prefer scripts under `scripts/format/` for manual formatting.
- Shell scripts should resolve repository helpers and sourced script modules
  dynamically from their own location, for example with `$SCRIPT_DIR`.
- It is acceptable and preferred to disable ShellCheck `SC1091` inline for
  intentional dynamic `source` calls that load repository helpers or script
  modules. Keep the suppression directly above the affected `source` line and
  do not use it for unrelated missing-file warnings.
- Treat Debian packaging in this repository as a single-package workflow.
  Do not introduce or propose per-service or per-app `.deb` splits unless the
  user explicitly asks to redesign packaging.
- When the user refers to local build or local deployment work, prefer the
  local `scripts/build-*.sh`, `scripts/deploy-*.sh`, `scripts/build-all.sh`,
  and `scripts/deploy-all.sh` flows rather than changing Debian packaging.
- For CI workflow reuse, prefer composite actions under `.github/actions/` for
  repeated step sequences. Keep job dependencies and artifact upload/download
  explicit in top-level workflow files when downstream jobs depend on them.
- Prefer dedicated repository scripts for coordinated version or release-note
  maintenance work when such scripts exist, rather than editing many related
  files manually.
- Prefer `./scripts/ci/go-duplication-analysis.sh` and
  `./scripts/ci/bash-duplication-analysis.sh` when validating repo-wide
  duplication changes locally.

## Project Conventions

- Repository-wide coding and testing conventions are documented in
  [CONTRIBUTING.md](CONTRIBUTING.md).
- Follow those conventions by default unless the user explicitly requests a
  different style for the current task.
- This includes requirement-traceable tests when requirement documents exist;
  use source-qualified IDs such as `system-metrics-svc/FR-001`.
- Follow the repository testing split for helper placement:
  - package-local or subproject-local `testutil` for local reuse
  - `shared/go/testutil/...` only for cross-module reusable testing primitives
- Follow the system testing rules in [tests/README.md](tests/README.md) when
  creating or updating top-level Python HyperionTF tests.
- Follow the release-note format documented in
  [docs/release-notes.md](docs/release-notes.md)
  when the task involves preparing or updating release-facing documentation.
- Use release-qualified subsection headings such as `RL-0.1.0 Summary` when
  editing release notes so repeated sections remain unique and lint-clean.

## Documentation Conventions

- New code should include meaningful docstrings for public and private
  structures, classes, methods, functions, type aliases, and interface members.
- Docstrings should describe the contract, correct usage, and architectural
  role when that role is relevant to understanding the code.
- When a design choice is non-obvious, add a concise inline comment near the
  implementation that explains why the code is shaped that way.
- Avoid comments that merely repeat the code. Prefer comments that clarify API
  behavior, invariants, side effects, lifecycle expectations, or integration
  boundaries.
