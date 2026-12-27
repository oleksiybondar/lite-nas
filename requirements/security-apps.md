# Security Applications

- `security-apps/IR-001`: Build Integrity and ClamAV as a standalone Security Tasks browser app. The Admin Panel embeds
  its two workflows by same-origin iframe, and the app sends authenticated calls to the existing Web Gateway task
  routes.
- `security-apps/IR-002`: Build USBGuard as a standalone browser app. The Admin Panel embeds it by same-origin iframe,
  and the app sends authenticated calls to the existing Web Gateway USBGuard routes.
- `security-apps/SR-001`: Enforce security or administrator access in the Admin Panel, each standalone app, and the
  existing Gateway routes. Validate browser responses and submitted actions at their API boundaries.
- `security-apps/IR-003`: Serve both apps through Nginx under `/apps/`, use shared language and UI packages, and include
  each in local build and deploy flows.
