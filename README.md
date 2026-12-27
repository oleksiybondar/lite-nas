# LiteNAS

LiteNAS is a lightweight, security-oriented self-hosted platform for Linux that is being built as a
set of small services, apps, and shared modules.

The repository already contains an implemented platform slice:

- shared Go modules for logging, configuration, messaging, and metrics support
- backend services for system metrics, ZFS metrics, auth, RBAC, stateful
  alert management, resource monitoring, and email notification delivery
- CLI apps for system metrics, ZFS metrics, and logging-manager operations,
  plus a user-scoped file writer used by File Service uploads
- a browser-facing admin panel and gateway for alerts and telemetry
- NATS-based internal communication between services and consumers
- a web gateway that serves packaged frontend assets and adapts browser API
  calls to internal services
- Debian packaging, deployment scripts, and CI/CD validation

The broader platform vision still extends beyond what is implemented today. Storage management,
deeper administration flows, and further hardening are being added
incrementally on top of the implemented services and applications.

## Table of Contents

- [Overview](#overview)
- [Goals & Philosophy](#goals--philosophy)
- [Architecture Overview](#architecture-overview)
- [Moments and Media Architecture](#moments-and-media-architecture)
- [Monorepo Structure](#monorepo-structure)
- [Core Features](#core-features)
- [Security Monitoring](#security-monitoring)
- [Event-Driven Design](#event-driven-design)
- [Technology Choices](#technology-choices)
  - [Go](#go)
  - [NATS](#nats)
- [Reference Setup (Home Lab)](#reference-setup-home-lab)
- [Security Approach](#security-approach)
- [Development Approach](#development-approach)
- [Subprojects & Documentation](#subprojects--documentation)
- [License](#license)

## Overview

LiteNAS started from a real home lab system used for low-power Linux and ZFS-based storage. That
operational baseline still matters, but the repository now contains working product and security flows.

The project now has an implemented first slice that seeds the platform architecture:

- a shared internal module layer
- multiple backend services
- a CLI consumer app
- a browser-facing web app and gateway for alerts and telemetry
- messaging-based service interaction over NATS
- frontend build output consumed by deploy and package assembly
- reproducible packaging, deployment, and install validation
- CI/CD checks for analysis, build, test, packaging, and package installability

These foundations support the current security monitoring, file, media, and
administration workflows as well as future product work.

## Goals & Philosophy

LiteNAS is built around a set of practical design principles:

- **Lightweight over complex**
  Focus on minimal overhead and efficient resource usage, making it suitable for low-power systems
  as well as larger environments.

- **Secure by default**
  Reduce attack surface, enforce least privilege, and review deployed controls regularly.

- **Self-hosted first**
  Full control over data, services, and infrastructure without reliance on external platforms.

- **Modular and extensible**
  Built as a collection of independent services that can evolve and scale over time.

- **Reproducible configuration**
  Ship reviewable host and service configuration with repeatable deployment.

- **Security aligned with best practices**
  Design decisions are guided by established security principles and industry-standard frameworks,
  with a focus on practical, real-world applicability.

- **Practical over theoretical**
  Features are driven by real usage needs rather than upfront design assumptions.

## Architecture Overview

LiteNAS is being built as a modular, event-driven platform composed of small, focused services
rather than a single monolithic application.

At a high level, the platform consists of:

- **System layer**
  Linux, ZFS, storage devices, networking, and host-level configuration.

- **Shared module layer**
  Reusable Go packages for logging, configuration, messaging, metrics, and related runtime support.

- **Service layer**
  Focused backend services added incrementally over time.

- **App layer**
  Consumer applications and later browser-facing frontend apps.

- **Messaging layer**
  NATS-based communication used to keep service boundaries explicit and loosely coupled.

- **Interface layer**
  Controlled entrypoints for CLI and later browser-facing administration.

The current implemented architecture is intentionally small, but it already reflects the intended
direction: thin service boundaries, shared foundations, explicit messaging, and reproducible build
and packaging flow.

A dedicated auth authority keeps PAM-backed host authentication, token
issuance, and emergency auth-state control out of the browser gateway.

## Moments and Media Architecture

Moments is the personal media application added in this branch to meet an
immediate household need. It was outside the original security branch scope.
Its authenticated gallery uses File Service for authorized file access and
Stream Service for media delivery. Moments persists gallery metadata, sharing,
tags, and covers; optional local workers provide captions and semantic search.
See the [Moments architecture](docs/moments-architecture.md) for current
boundaries and limitations.

## Monorepo Structure

LiteNAS is organized as a monorepo so that services, apps, packaging, CI/CD, and shared logic can
evolve together.

The structure is already taking shape around a few main areas:

- `shared/`
  Shared Go modules used by multiple services and apps.

- `services/`
  Backend services and gateway components.

- `apps/`
  Consumer applications and frontend app projects.

- `requirements/`
  Requirement documents used to define services and apps before or alongside implementation.

- `tests/`
  Python HyperionTF system tests grouped by infra, CLI, API, and UI category.
  These verify installed LiteNAS behavior above service-local unit,
  integration, and contract tests.

- `scripts/`
  Build, test, CI, deployment, formatting, packaging, and developer helper scripts.

- `packaging/`
  Debian packaging templates, metadata, and supporting files.

- `.github/`
  CI workflows and reusable composite actions.

## Core Features

LiteNAS is an evolving platform. Some capabilities already exist in initial form, while others are
still planned.

Current implemented focus:

- **Shared runtime and messaging foundations**
  Reusable internal modules for logging, configuration, messaging, and metrics support.

- **Monitoring and alerting slice**
  System metrics, ZFS metrics, resource-monitor rule evaluation, and
  logging-manager state tracking now provide an implemented monitoring path.
  System and security email notifier services extend that path into operator
  email delivery through local Postfix.

- **Security monitoring (SIEM)**
  Log Analysis consumes validated rsyslog records and runs configured detection
  plugins. Network Security correlates blocked TCP attempts. Mount, service,
  antivirus, integrity, and watchdog services contribute observations and alerts.
  Security Logging Manager stores alert state and occurrences, while Security
  Email Notifier delivers selected alerts. See [Security Monitoring](docs/security-monitoring.md).

- **Authentication authority**
  `auth-service` owns PAM-backed host authentication, token issuance, and
  auth-state events behind the internal messaging boundary.

- **Internal authorization and service authentication**
  `rbac-service` resolves host-backed role and capability decisions, while
  service-to-service token flows allow internal services to authenticate over
  the messaging boundary.

- **Stateful alert management**
  `system-logging-manager` and `security-logging-manager` consume alert
  lifecycle updates, persist current state and occurrences, and provide a
  CLI-friendly state-based alert surface.

- **Email notification delivery**
  `system-email-notifier` and `security-email-notifier` consume alert events,
  render packaged HTML email templates, and deliver through local Postfix with
  support for authenticated upstream SMTP relay configuration.

- **User-scoped upload staging**
  `lite-nas-file-writer` performs bounded stage operations under a non-root
  Unix identity. It is built and packaged with a restricted sudoers rule and
  dedicated AppArmor profile. File Service uses it for resumable upload staging and publication.

- **Files and personal media**
  File Service and File Explorer provide authorized file operations. Stream
  Service delivers media to Moments, which provides gallery and collection
  workflows with persistent metadata.

- **Backup and restore**
  The root-owned Backup and Restore service stores versioned, per-application
  snapshots. Its CLI and admin-panel workflows support backup, comparison,
  replace or merge restore, and reviewed text merge sessions. Packaged targets
  cover LiteNAS and selected host security and network configuration. See the
  [service guide](services/backup-restore/README.md) for target and restore limits.

- **Event-driven service communication**
  Internal communication over NATS using request/reply and event-oriented patterns.

- **Browser-facing gateway and admin shell**
  `web-gateway` serves packaged `admin-panel` assets and adapts browser-facing
  `/api` auth, alert, and metrics endpoints to internal service calls while
  serving the SPA entrypoint for non-API browser navigation paths. The current
  browser app exposes system and security alert management as well as system
  and ZFS metrics views.

- **Reproducible packaging and deployment**
  Debian packaging, deployment scripts, frontend asset handoff, and install validation for the
  current platform slice.

- **CI/CD validation**
  Analysis, build, test, package, frontend build, duplication, and installability checks wired into
  the repository workflow.

Planned expansion areas:

- **ZFS-based storage management**
  Reliable storage built on top of ZFS, with a focus on data integrity, flexibility, and efficient
  use of resources.

- **Monitoring and resource supervision**
  Broader monitoring domains, richer alert sources, and deeper operator-facing
  supervision beyond the current system and ZFS resource slice.

- **Security and hardening**
  Continue reducing attack surface, enforcing least privilege, and maintaining
  a secure baseline. Operators can use OpenSCAP for compliance assessment.
  LiteNAS does not plan a separate host assessment or remediation engine.

- **Event-driven service coordination**
  Internal components are designed to communicate through an event-driven model, enabling loose
  coupling and extensibility.

- **Web-based administration**
  Richer browser-facing administration built on top of the gateway and
  admin-panel implementation, with more domain coverage still planned beyond
  the current alerts and telemetry surfaces.

- **Remote access (VPN)**
  Secure access to the platform through controlled network entry points.

## Security Monitoring

The implemented host-focused SIEM path receives selected records through
rsyslog, evaluates Log Analysis rules and Network Security detectors, and
records alert lifecycles and occurrences in Security Logging Manager. Its
current sources include authentication, privilege, USB, mount, antivirus,
integrity, service availability, and blocked TCP activity. Security Automation
can perform configured, bounded responses to selected detections. Operators
can inspect alerts and rules in the CLI and admin panel; selected alerts can
also be emailed. See [Security Monitoring](docs/security-monitoring.md) and the
[Security Automation reference](docs/security-automation-reference.md) for
the shipped scope, standards references, and limits. OpenSCAP is a separate
operator-led compliance assessment workflow.

Operational Safety Automation can respond to configured power and CPU
temperature alerts with linked CPU frequency caps. The packaged rules are
empty; see the [CPU rule guide](docs/operational-safety-cpu-rules.md) for the
event IDs, four-rule example, and hardware checks before enrollment.

## Event-Driven Design

LiteNAS is designed around an event-driven approach to enable loose coupling between components and
support incremental system evolution.

Instead of relying on tightly integrated control flows, components are intended to communicate
through events that represent changes in system state, actions, or requests. This allows services to
operate independently while still participating in coordinated workflows.

### Decoupled Components

By using an event-driven model, individual services do not need direct knowledge of each other. This
reduces dependencies and makes it easier to:

- Add or remove services without impacting the entire system
- Evolve components independently
- Isolate failures and limit their impact

### Asynchronous Workflows

Events enable asynchronous processing, allowing the system to react to changes without blocking
execution. This is particularly useful for:

- Monitoring and alerting
- Automation tasks
- Background processing

### Messaging Layer

LiteNAS is expected to use a lightweight messaging system to facilitate communication between
components. The focus is on simplicity, reliability, and minimal operational overhead.

The messaging layer acts as the backbone of the platform, enabling services to publish and consume
events without tight coupling.

### Integration with Monitoring

The event-driven model integrates naturally with other parts of the system:

- Monitoring components can emit events when system state changes
- Services can react to validated observations and publish alert lifecycles
- Automation workflows can be triggered by defined service conditions

This lets services report changes in host state through explicit contracts.

### Event Design Approach

The event-driven architecture is introduced gradually, with a focus on:

- Keeping communication patterns simple and understandable
- Avoiding unnecessary complexity
- Ensuring that the system remains observable and debuggable

The goal is to enable flexibility and extensibility without sacrificing clarity or control.

## Technology Choices

LiteNAS is intended to favor simple, well-understood technologies that provide strong performance,
low operational overhead, and good long-term maintainability.

The focus is on choosing tools that align with the goals of lightweight operation, clear
architecture, and ease of development.

### Go

Go is the intended primary implementation language due to its balance between simplicity,
performance, and practicality.

- **Lightweight and efficient**
  Well-suited for system-level tooling and services with minimal resource overhead.

- **Simple concurrency model**
  Built-in primitives make it easier to implement concurrent and event-driven components.

- **Maintainability**
  Clear syntax and minimal language complexity help keep codebases understandable over time.

- **Practical ecosystem**
  Strong standard library and good support for networking, system interaction, and service
  development.

Go also provides a relatively smooth transition path from scripting languages such as Python, while
offering better control over performance and deployment.

### NATS

NATS is the selected messaging backbone for event-driven communication between components and is
already used by the initial implemented platform slice.

- **Simplicity**
  Minimal configuration and straightforward operational model.

- **Lightweight**
  Designed to run efficiently even on constrained systems.

- **High performance**
  Supports fast, low-latency message exchange between services.

- **Flexible communication patterns**
  Supports publish/subscribe and request/reply models, enabling a range of interaction styles.

NATS aligns well with the goals of keeping the system decoupled while avoiding the complexity of
heavier messaging systems. The installer provisions separate Docker bridges
and brokers for operational, security, and AI traffic. Cloudflare Tunnel
and Tailscale use separate ingress bridges when enabled. See
[Docker network segmentation and access paths](docs/docker.md#network-access-paths)
for the current migration status and allowed traffic.

## Reference Setup (Home Lab)

LiteNAS is informed by a real, continuously used home setup rather than a purely experimental lab
environment.

The original goal of this setup was to provide a low-power, reliable storage system for personal
data such as photo and video libraries. It operates today as a shared storage and backup solution,
managed primarily through the command line and based on simple mirroring on low-power hardware.

The current setup is based on:

- **Raspberry Pi 5**
- **Powered USB hub**
- **2 × 2TB WD Elements SSD (USB)**
- **Local network with VPN-based remote access (Tailscale)**

In its initial form, the system was accessed via CIFS and managed primarily through the command
line. It provided:

- ~25–30 MB/s over network (CIFS)
- Up to ~200 MB/s direct disk writes
- Power consumption below ~30W

This demonstrated that a low-power system can deliver acceptable performance for home storage and
backup use cases.

LiteNAS is intended to build on top of this working foundation. The goal is to evolve the setup into
a more structured, secure, and reusable platform by introducing:

- OpenSCAP-based compliance review
- Improved access methods (e.g. NFS alongside CIFS)
- Better usability through a web-based interface
- Stronger security and controlled access patterns

It is important to note that LiteNAS is not limited to this hardware. The platform is designed to be
portable across Linux-based systems and can be deployed on more powerful machines or cloud
environments if needed.

The Raspberry Pi environment serves as a lower-bound reference, ensuring that the system remains
efficient while still being practical for everyday use.

## Security Approach

Security is a core aspect of the LiteNAS design and is treated as an ongoing process rather than a
one-time configuration.

The intended system is designed to minimize exposure and enforce least privilege.
Operators review host compliance with OpenSCAP and selected benchmark content.

### Minimal Exposure

LiteNAS is intended to follow a model where services are not directly exposed to the public
internet.

- External access is restricted to controlled entry points
- Internal services remain isolated within the private network
- Remote access is provided through VPN-based solutions

This approach reduces the attack surface and avoids unnecessary public endpoints.

### Controlled Access

Access to the system is intended to be explicit and limited:

- Authentication is required for all remote access
- Network boundaries are enforced between internal and external components
- Services are exposed only when necessary and in a controlled manner

### VPN-First Connectivity

Remote access is expected to be handled through secure networking solutions such as Tailscale,
allowing services to remain private while still being accessible when needed.

This avoids the need for direct WAN exposure and simplifies the overall security model.

### Compliance Review

Operators can use OpenSCAP with a selected benchmark profile to assess host
configuration. LiteNAS ships hardened service defaults and runtime security
monitoring; OpenSCAP assessment and host-specific follow-up remain operator
workflows.

### Principle of Least Privilege

LiteNAS is intended to be designed with the principle of least privilege in mind:

- Services should operate with only the permissions they require
- Access between components should be restricted by default
- Sensitive operations should be isolated where possible

### Incremental Hardening

Security improvements are introduced incrementally as the system evolves:

- Hardening decisions are validated in a real environment
- Changes are driven by practical needs and observed risks
- Complexity is avoided unless it provides clear security benefits

The goal is to maintain a balance between strong security practices and system usability, ensuring
that the platform remains both safe and practical for everyday use.

## Development Approach

LiteNAS is developed incrementally, with a deliberate focus on building a reproducible foundation
before introducing higher-level functionality.

The development process starts from the system itself. Core infrastructure, packaging, service
wiring, and baseline configuration are established first so later product work can build on a
repeatable base instead of ad hoc local setup.

### Foundation First

Rather than implementing complex features upfront, development focuses on small, reusable building
blocks and infrastructure-completing slices:

- Core system interactions
- Basic service and app components
- Simple and well-defined interfaces
- Reproducible packaging and CI/CD flow

This approach helps ensure that each part of the system remains understandable and reliable as the
platform evolves.

The repository now builds, deploys, packages, and validates several working
services and apps together. Development continues on storage, administration,
policy behavior, and product workflows.

### Code Quality and Tooling

The repository already emphasizes code quality, consistency, and maintainability:

- Linting and formatting rules are defined from the start
- Automated checks are integrated into development workflows
- CI pipelines enforce analysis, build, test, and package validation
- Repo-wide duplication checks are enforced for Go and shell code rather than
  only within individual language-module boundaries

A target level of test coverage is used to help ensure reliability and reduce the risk of
regressions.

The repository also treats test duplication as real maintenance debt. Repeated
test setup is expected to move into named helpers, fixture builders, and
`testutil` packages when reuse crosses package, subproject, or module
boundaries.

### Iterative Development

Features are introduced gradually, based on real usage and practical needs:

- Functionality is added when required, not pre-designed in full
- Components are refined over time rather than rewritten
- Feedback from actual usage guides further development

This reduces the likelihood of large, disruptive refactoring efforts and helps keep the system
stable as it grows.

### Balancing Simplicity and Structure

The goal is to maintain a balance between:

- **Simplicity** — avoiding unnecessary abstraction and complexity
- **Structure** — ensuring the system remains organized and extensible

By establishing clear foundations early, LiteNAS aims to support long-term evolution without
requiring major architectural changes.

## Subprojects & Documentation

The top-level repository now acts as both:

- the high-level platform overview
- the entry point to implemented subprojects and project documentation

Useful starting points:

- [`docs/email-notifiers.md`](docs/email-notifiers.md)
  Operator-facing setup, relay configuration, and CLI testing flow for the
  system and security email notifier services.

- [`RELEASE_NOTES.md`](RELEASE_NOTES.md)
  Release-level summary of what has already been established and what later slices add.

- [`requirements/system-metrics.md`](requirements/system-metrics.md)
  Example requirements for an initial backend service slice.

- [`requirements/system-metrics-cli.md`](requirements/system-metrics-cli.md)
  Example requirements for an initial consumer app slice.

- [`requirements/web-gateway.md`](requirements/web-gateway.md)
  Requirements for the browser-facing gateway.

- [`requirements/admin-panel.md`](requirements/admin-panel.md)
  Requirements for the browser app and BFF session behavior.

- [`requirements/auth-service.md`](requirements/auth-service.md)
  Requirements for the PAM-backed authentication authority.

- [`requirements/rbac-service.md`](requirements/rbac-service.md)
  Requirements for the internal authorization decision service.

- [`services/file-service/requirements.md`](services/file-service/requirements.md)
  File Service requirements for RBAC-checked, resumable uploads and
  downloads.

- [`apps/file-writer/requirements.md`](apps/file-writer/requirements.md) and
  [`apps/file-writer/README.md`](apps/file-writer/README.md)
  Requirements and CLI/deployment contract for the packaged upload-stage writer.

- [`services/stream-service/requirements.md`](services/stream-service/requirements.md)
  Stream Service requirements for authorized media delivery, seeking,
  and Live Photo support.

- [`requirements/resources-monitor.md`](requirements/resources-monitor.md)
  Requirements for the rule-based alert source that consumes system and ZFS
  metric events.

- [`requirements/logging-managers.md`](requirements/logging-managers.md)
  Requirements shared by the system and security logging-manager services.

- [`services/web-gateway/README.md`](services/web-gateway/README.md)
  Architectural role and boundaries of the browser-facing gateway.

- [`services/auth/README.md`](services/auth/README.md)
  Architectural role and boundaries of the auth service.

- [`apps/admin-panel/README.md`](apps/admin-panel/README.md)
  Structure, build flow, and packaging role of the browser application.

## License

This project is licensed under the GNU General Public License v3.0 (GPLv3).

See the LICENSE file for details.
