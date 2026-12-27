# Moments Backend Requirements

These requirements define the implemented gallery metadata increment. The
existing browser-session requirements remain in
[moments-skeleton.md](moments-skeleton.md).

- **moments-backend/FR-001:** Authenticated users can create, list, read, edit,
  and delete gallery metadata. Albums have one File Service-authorized source
  directory; collections have explicit file and directory references. Metadata
  deletion removes the gallery's dependent records and path metadata no longer
  used by another gallery, but never deletes an original file.
- **moments-backend/FR-002:** The owner can change membership and metadata.
  Shared members have read-only metadata access. Public metadata is visible to
  authenticated LiteNAS users. Hidden galleries and their tags, references,
  and jobs are not enumerable.
- **moments-backend/FR-003:** Source paths are resolved and authorized through
  File Service before album creation or collection reference addition. File
  Service provides per-file `stat` and source-backed media metadata routes with
  its normal Auth/RBAC checks. The configured picker starting directory itself
  cannot be used as an album source; users must choose a different folder. The
  album picker can create a child folder through File Service and select it as
  the source.
  A separate media processor receives a path and exact-path grant over NATS,
  reads only needed source chunks through File Service, and returns the same
  metadata fields. Moments enriches location and persists the returned tags.
- **moments-backend/FR-004:** An owner can start a bounded full rescan, poll
  durable progress, renew its volatile user JWT by same-user polling, and cancel
  work. A successful scan atomically reconciles changed path metadata and
  gallery links, removing a path only after File Service confirms deletion.
  Partial, failed, and cancelled scans preserve previously published records.
  Caption scans use a seven-day File Service-only read grant for the gallery
  files fixed at job start. They continue after browser logout and resume from a
  database flag and progress checkpoints after ten images or thirty minutes,
  whichever comes first. After a service restart, images since the last
  checkpoint may be repeated. The grant is
  revoked at completion.
  For each caption, Moments sends only the source path and grant to the caption
  service. The caption service fetches bounded chunks directly from File Service
  over NATS and does not retain source bytes after inference. File Service
  rechecks the grant and current read permission for every chunk.
  Generated captions should name the main visible subject, including a
  recognizable foreground animal when the caption model can identify it.
- **moments-backend/FR-005:** Gallery listing, published media, and tag
  aggregates are paged or bounded and apply metadata visibility before
  filtering or counting. Gallery listing uses page/size metadata; search
  includes albums and collections by default and matches name, description,
  user tags, and all published scan tags.
- **moments-backend/FR-007:** Owners can create, rename, and remove gallery-level
  user tags. Gallery reads include user and scan tags with a type discriminator.
  User tags survive rescans and source changes; scan-derived tags remain
  read-only to clients.
- **moments-backend/FR-008:** File Service extracts validated JPEG EXIF GPS
  coordinates. Moments resolves a nearby city from packaged offline GeoNames
  data and indexes the city, country, and alternate names for case- and
  accent-insensitive gallery search and location filtering. Sources without
  usable GPS or a nearby city remain unlabelled.
- **moments-backend/FR-009:** A completed browser upload in an owned Moments
  album triggers metadata extraction for that file only. Existing gallery
  records remain published. Shared source metadata is keyed by canonical file
  path, while gallery links retain membership and Live Photo pairing. An
  upload refreshes references in the owner's collections. Unchanged full-scan
  paths retain their gallery link identity and source tag associations.
- **moments-backend/FR-010:** Authenticated users can maintain a private,
  owner-scoped list of Unix logins with optional first name, last name, and
  nickname. Saving or listing a login does not resolve account existence.
  Private gallery sharing can select saved logins and resolves them through
  RBAC only when the owner grants access. Moments may request the fixed public
  avatar path for a saved login; unknown accounts and unavailable avatar files
  produce the same empty avatar result in the UI.
- **moments-backend/FR-006:** A gallery may store an optional opaque JSON
  thumbnail recipe and a separate optional uploaded PNG/JPEG image. Asset
  reads follow gallery visibility; only the owner can upload or delete it.
- **moments-backend/IR-001:** Moments uses the installed nonroot service,
  SQLite state directory, configured loopback File Service origin, and narrow
  systemd/AppArmor write permissions. Restart marks interrupted scans failed.
- **moments-backend/IR-002:** Moments, File Service, and Stream Service expose
  same-origin OpenAPI documents and browser API references. Moments uses the
  same Scalar reference as web-gateway; File Service and Stream
  Service continue to bundle Swagger UI assets.
- **moments-backend/IR-004:** Caption, vector, and translation workers share
  lazy model lifecycle handling. Starting a worker connects its NATS API without
  loading inference weights; status uses installed-model metadata without
  warming or extending the model cache. The first validated inference loads the
  required model resources. Subsequent tasks reuse them, and five minutes of
  inactivity after the last task completes releases sessions and tokenizers
  without stopping the service. In-flight inference must never be evicted.
  The next task loads the resources again. Translation directions and language
  detection load independently on demand and share the worker's idle deadline.
  Translation retains only one direction's sessions at a time.
  Explicit administrator reload and verified embedding upgrades remain supported.
  Administrators can set the global `ai.offload` setting to string `"true"` or
  `"false"` through the settings HTTP and NATS APIs. It defaults to `"true"` for
  new installations and upgrades. A persisted false retains models after first
  use without making startup eager. Live updates apply to all enabled workers
  without restart and are retried on failure. Re-enabling starts a fresh
  five-minute idle interval; repeated unchanged policy updates do not reset it.
  Workers fetch the saved policy through a restricted policy-only NATS RPC
  before accepting inference. The AI settings UI exposes the switch and its
  behavior in English, Ukrainian, and Danish.
- **moments-backend/IR-005:** The default-on `ai.singleBackgroundModel` setting
  permits at most one background model task at a time, independently of idle
  offloading. Media processing is exempt and can run alongside model tasks when
  parallel background processing is enabled. Before dispatching work to a
  different model worker, Moments must receive an unload acknowledgment from
  previously used model workers. Consecutive tasks using the same worker retain
  its cache. Failed unloads leave the next task queued for retry. Enabling this
  policy while model tasks are running lets them finish before further model
  dispatch; disabling it restores existing bounded model concurrency. While a
  background model task is active, ordinary searches use text matching without
  query translation or embedding; explicit semantic searches return unavailable.
  Queue HTTP/NATS entries include their worker for pending, planned, and running
  tasks.
  Administrators can explicitly unload any model from its AI-page icon-and-label
  button or HTTP API. The worker unload RPC waits for active inference, releases
  cached resources, and leaves the worker available for lazy loading. Explicit
  and queue-driven unloads work even when idle offloading is disabled.
- **moments-backend/IR-003:** Run the Moments API, media processor, caption,
  vector, and translation services from application files installed in their
  images under dedicated host UID/GID mappings and container AppArmor profiles.
  Mount only each service's configuration, transport trust and client identity,
  and required data: the API's signing certificate, offline city data, SQLite
  state, and `moments.log`; the media processor's own host log file; and the
  caption, vector, and translation workers' respective model directories and
  individual host log files. Keep configuration and certificates read-only,
  and grant writes only to the API state/log, processor and model worker logs,
  and vector model paths that require them. Use the host user namespace so
  numeric service UIDs/GIDs reach host ACLs unchanged. Keep uncaught Python
  model errors visible through the host journal.
- **moments-backend/IR-004:** Run each container's application in the foreground
  through a direct, exec-form Dockerfile `ENTRYPOINT`, with attached `docker run`
  so systemd receives its output and exit status. Preserve non-root image
  defaults and pass the host service UID, primary GID, and required
  supplementary GIDs at runtime.
