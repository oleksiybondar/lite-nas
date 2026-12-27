# Moments metadata service

Moments is the private Go API for gallery metadata. It reuses the existing
LiteNAS login, refresh, logout, and current-user routes. Original media and
filesystem permissions remain with File Service; Stream Service serves browser
playback and previews. The Moments database contains paths, derived metadata,
and active job-scoped path grants, but not original media bytes or browser access
tokens. See the [local model guide](../../docs/moments-models.md) for model
setup and limits.

## API documentation

On the standalone Moments host, open `/api/docs` for the Scalar API reference
or `/api/openapi.json` for Huma's generated contract. The reference loads a
pinned Scalar bundle from the CDN. File Service provides
`/f/docs` and `/f/openapi.json` when `api_docs.enabled=true`; Stream Service
provides `/s/docs` and `/s/openapi.json`. All three load their schemas from the
same origin. File Service docs require an authenticated user.

| Route                                                           | Purpose                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| --------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `POST /api/auth/login?redirect_to=...`                          | Issue session cookies and echo a validated app-local path in `data.redirect_to`; unsafe paths resolve to `/`. The browser performs navigation.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `POST /api/auth/password/start`                                 | Start an on-demand PAM password conversation for the signed-in user.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `POST /api/auth/password/reply`                                 | Answer the next PAM prompt; an expired-password login issues cookies only after PAM succeeds.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `GET /api/config`                                               | Return the authenticated user's configured `workingDir` used to start file and folder pickers.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `POST /api/galleries`                                           | Create an `ALBUM` or `COLLECTION`. Albums require an authorized, existing `uploadDirectory`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `GET /api/galleries`                                            | List accessible albums and collections together, newest first. `page` defaults to 1; `size` defaults to 20 and is capped at 500. The existing `items` and `metadata` remain unchanged. `matchingMedia` has separate `items`, `total`, `limit`, and `offset` for distinct image paths matching `q` or `location`; use `mediaLimit` and `mediaOffset` to page them. Each image includes file metadata, caption, tags, and `linkedGalleries` (`id`, `name`, `type`, `ownerId`) limited to galleries visible to the caller. Repeated `ownerId`, `type`, `visibility`, `mediaType`, and `location` filters use OR within a field and AND across fields. `q` searches gallery names, descriptions, user tags, scan tags, person names, and generated captions. Location and media tag search folds case and Latin accents. |
| `GET/PATCH/DELETE /api/galleries/{galleryId}`                   | Read, owner-edit, or delete gallery metadata. Deletion never deletes original files.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `GET /api/collections/{galleryId}/references`                   | List explicit file and directory references.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `POST/DELETE /api/collections/{galleryId}/files`                | Add or remove `{ "path": "/absolute/path" }`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `POST/DELETE /api/collections/{galleryId}/directories`          | Add or remove a directory reference with the same body shape.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `GET /api/galleries/{galleryId}/shares`                         | Owner-visible member IDs.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `POST /api/galleries/{galleryId}/shares`                        | Owner adds a member by `{ "username": "oleksiybondar" }`; Moments resolves the login through RBAC and stores its stable UID.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `PUT/DELETE /api/galleries/{galleryId}/shares/{userId}`         | Owner-controlled read-only sharing.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `GET /api/friends`                                              | Search the authenticated user's saved contacts by `q` and page them with `page` and `size` (defaults 1 and 20; maximum size 500). Returns `items` and `metadata` with page, size, total count, and total pages. Search matches usernames and saved display names; it does not search or discover accounts.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `PUT/DELETE /api/friends/{username}`                            | Add/update or remove a Unix login and optional first name, last name, and nickname. The list accepts unknown logins and does not search accounts.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `PUT/GET/DELETE /api/galleries/{galleryId}/thumbnail/image`     | Store, serve, or remove an optional uploaded PNG/JPEG cover. PUT accepts `image/png`, `image/jpeg`, or `application/octet-stream`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `POST/GET /api/galleries/{galleryId}/scans`                     | Start a metadata-only full rescan or page the owner's job history. Pass `kind=MEDIA` or `kind=CAPTION` when listing one job type.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `POST /api/galleries/{galleryId}/caption-scans`                 | Owner-only caption generation. JSON `{ "force": false }` skips already-captioned images; `true` regenerates them. The job uses the existing scan polling and cancellation routes.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `GET/DELETE /api/scans/{scanId}`                                | Same-user progress polling or cancellation. Source grants are issued before jobs enter the queue, so polling does not renew worker credentials.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `GET /api/scans/active`                                          | List the signed-in owner's in-flight media, caption, and vector jobs with gallery names and progress.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `GET /api/galleries/{galleryId}/media-metadata`                 | Page the last successfully published scan records.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `POST /api/galleries/{galleryId}/media-metadata`                | Owner-only update for one completed album upload: `{ "path": "/absolute/album/file.jpg" }`. The file is reauthorized through File Service, and only changed metadata for that path is updated.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `POST /api/galleries/{galleryId}/media-person-tags`             | Owner-only name tag for a linked image: `{ "path": "/absolute/photo.jpg", "name": "Ada" }`. Names are shared by every gallery linked to that file and survive rescans.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `GET /api/galleries/{galleryId}/tags`                           | Return both user tags and aggregated scan tags. Each tag has `type=USER` or `type=AUTO`, a `category`, `value`, and `count`. For user tags, `category=USER` and `count=1`; for auto tags, count is the number of media records carrying that tag.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `GET/POST /api/galleries/{galleryId}/user-tags`                 | List user tags or create one with `{ "value": "Family" }`. Reads follow gallery visibility; creation requires the owner.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `GET/PATCH/DELETE /api/galleries/{galleryId}/user-tags/{tagId}` | Read, rename with `{ "value": "Friends" }`, or remove one user tag. Reads follow gallery visibility; only the owner can mutate. Values are unique per gallery after case folding and Unicode normalization.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |

The authenticated Moments header polls `/api/scans/active` to show the owner's live jobs.
The idle worker checks every gallery at startup and hourly. When `automatic_media_scans=true`,
it scans media using the Moments system account; File Service and RBAC decide which sources
that account can read. The same pass then schedules configured caption and vector jobs.
Each automatic job persists its own progress and failure state.

Search shows albums and collections before individual photos in the Moments UI.
`GET /api/galleries/{galleryId}/media-metadata?lang=uk` returns current saved caption
translations when available, falling back to the source caption. Language changes
can refresh this metadata without reloading gallery files.
`GET /api/locations?prefix=ma&limit=25&offset=0` returns `{ "items": ["Madrid, Spain"], "hasMore": true }`.
The authenticated suggestions include only location tags on galleries visible to the caller.
`prefix` matches the start of a case- and accent-folded place name; omit it to browse
all known places. `limit` defaults to 25 (maximum 100), and `offset` pages through
the ordered results.
The feed requests literal matches first and semantic-only matches separately.
Literal matching considers saved translations across languages and counts query
words across fields: one of one or two, two of three to five, four of six to
eight, and half rounded up for longer queries. Semantic search embeds the whole
original query with multilingual E5; no translation is needed for inference.
Semantic vectors contain text derived from each physical file's caption, source
tags, and person names; no original image bytes enter the text-model worker.
`searchMode=literal` and `searchMode=semantic` select the independent paginated
result sets; semantic results exclude literal matches by default.
For administrators, `includeLiteral=true` includes literal results for calibration
previews and `searchThreshold` overrides the similarity threshold for a preview. The response
sets `semanticIncomplete` if any visible candidate lacks a current vector.
Administrators can preview and save the global E5 cutoff at
**Settings → AI search calibration**. The initial 0.75 cutoff is provisional.
Requests without `searchMode` retain the legacy combined-search behavior.
Pass `disableE5Vectors=true` to `GET /api/galleries` to skip semantic vector
ranking for that request; lexical text matching and gallery results remain
available.

Huma validates typed route and query inputs. Gallery IDs are UUIDs. Paths use
File Service's clean absolute Unix path namespace. At creation or reference
addition, Moments asks File Service `/f/stat/<path>` to resolve the canonical
path, check its kind, and apply the initiating user's Auth/RBAC read permission.
The canonical path is the scan identity; a move creates a new identity on the
next scan.
The browser continues to load an album's files directly from
`GET /ls/<uploadDirectory>?recursive&files-only`; Moments does not proxy the
full album file listing.

Owners may set `wallRenderStrategy` to `mosaic`, `justified`, `masonry`, or
`grid` on creation or PATCH. Moments stores the choice per album or collection,
returns it in gallery metadata, and defaults to `mosaic` when omitted.

Every gallery operation requires a valid LiteNAS access token. The owner may
mutate metadata. Explicit members have read-only metadata access. `PUBLIC`
means readable by **authenticated** LiteNAS users; it never grants Unix file
access. New albums and collections default to `PUBLIC` unless creation
specifies `PRIVATE`. Unknown and hidden private galleries both return 404. Only the owner
can see shared-member IDs and scan jobs. The service does not store a second
profile or appearance settings document; those remain with File Service.

Gallery create, detail, patch, and list responses include a `tags` array with
both tag types. User tags belong to the gallery itself and survive rescans and
source-directory changes. Scan tags are read-only and track the currently
published media; rescan publication updates changed file metadata and gallery
links in place. It removes a link only after File Service confirms its source
path is gone. Explicit collection membership changes can also unlink media.

`thumbnailPath` is an optional clean absolute image path on create or PATCH.
Moments checks its read permission and image class with File Service, then
stores the canonical path. Clients render it through File Service or Stream
Service. `thumbnailGeneration` is an optional JSON value on create or PATCH,
limited to 16 MiB and stored unchanged. It may contain frontend-generated data
URLs. An uploaded image is a separate optional field, exposed as
`thumbnailImageUrl`. Uploading a cover clears `thumbnailPath`; clients show a
selected path first, then an uploaded image, then the first accessible gallery
image. Uploaded images are limited to 20 MiB, PNG/JPEG, 8192 pixels on either
side, and 50 million pixels. An upload never reads an original file path
through Moments.

## File Service media operations

File Service adds `GET /f/stat/<absolute-host-path>` and
`GET /f/metadata/<absolute-host-path>` (internal paths `/stat/...` and
`/metadata/...`). Both authenticate every request and repeat the normal scope
and RBAC read checks. The metadata response contains a media class, a safe
content type, dimensions when the built-in image decoder supports the file,
and source-backed tags. The extractor reads JPEG EXIF description,
camera make, camera model, original capture timestamp, and validated GPS
coordinates. Moments first checks its persisted reverse-geocoding cache, then
queries the configured Nominatim endpoint at most once every 15 seconds. The
online result can include a street, city, and country. Network failures and
rate-limited lookups fall back to the packaged GeoNames `cities1000` extract,
which resolves a nearby city such as `Málaga, Spain`. Alternate place names
and Latin accents are included in the search key. Locations farther than 50 km
from an offline city remain unlabelled when an online result is unavailable.
GeoNames data attribution is documented in `data/README.md`. Set
`geocoder_url=` in the storage configuration to disable online lookups or point
it to another Nominatim-compatible HTTPS endpoint.
The extractor returns an empty tag array when textual fields are absent.
Format classification is derived from the file
extension; callers must still handle malformed or unsupported source content.
Media scans send each path and the job-scoped grant to the separate Go media
processor over NATS. It checks source identity and reads up to 16 MiB of image
bytes through File Service's grant-scoped NATS route before returning this same
metadata response. Moments enriches location and publishes the result. File
Service still provides the existing HTTP metadata route for other callers.

Optional image captions use Hugging Face's local SmolVLM-256M-Instruct ONNX
model. It describes the image in English; identification is best effort, and
a forced caption scan is needed to regenerate existing BLIP captions. Debian
and local deployment use the versioned captions image to download and
checksum the pinned model at
`/usr/local/lib/lite-nas/moments/smolvlm-model`. The model remains root-owned and
read-only to the caption container. Caption and vector images extend a shared
Ubuntu 26.04 Python/ONNX base. One architecture-specific compressed archive
contains the Go API, media processor, and model service images. Each model
image contains its Python code and one-shot setup tools; weights remain on the
host dataset. The API runs in Docker under its dedicated host UID, and the
media processor runs as the internal `lite-nas` user (UID 10001). Both have
dedicated AppArmor profiles, read-only root filesystems, dropped capabilities,
and separate NATS identities. The model containers retain their own resource
limits and profiles.
Repeated deployments reuse the verified download; setup failure stops the
deployment and is reported. Old BLIP weights are left untouched. Inference
is offline and does not write model files. The model API now identifies the
caption worker as `caption`; clients using the old `blip` ID must update.
The caption container is limited to
128 MiB RAM and up to 2 GiB swap; sufficient host swap must be available or the
worker may be terminated. When weights are unavailable, existing captions are
retained. Set
`caption_script=` to disable the service. Captions are stored once per file path,
shared across linked galleries, and searchable through `q`. The caption service
reads image bytes from File Service over NATS in ordered 8 MiB chunks; the
16 MiB NATS message ceiling stays unchanged. The caption service accepts one
upload at a time and discards incomplete uploads after five minutes. Images
are not stored in the Moments database or staged on disk.

Caption jobs keep a resume flag and their fixed source list in SQLite. Counters
are checkpointed after ten images or thirty minutes, whichever comes first,
and once when a job ends.
After a restart, the service may repeat images processed since the last
checkpoint. Each generated caption is still saved immediately. Image bytes are
transferred in memory and caption model weights are mounted read-only.

Optional semantic search uses `intfloat/multilingual-e5-small` with ONNX Runtime.
The vectors image verifies the E5 model in
`/usr/local/lib/lite-nas/moments/e5-model`. Existing `embeddinggemma`
configuration is interpreted as E5; old model files remain untouched.
The vectors image pins its ONNX Runtime version so the runtime remains
consistent across distribution builds. The vectors container can write only
inside its own model directories to download and validate the latest upstream
ONNX revision after an administrator request. Each candidate is loaded and
smoke-tested before an atomic active-revision switch. Vector requests use NATS
RPC in bounded batches; the vector service has no database or original-media
mount. All three model services share a lazy model runtime: NATS and metadata
status remain available without loaded weights. The first inference loads the
needed sessions; they are reused until five minutes after the last task completes,
then released without stopping the service. Status polling does not extend this
deadline. Translation retains only the active direction pair, along with its
on-demand language detector. The administrator's default-on `ai.offload`
setting controls eviction for all three workers. Setting it to `"false"` keeps
resources resident after first use; re-enabling starts a fresh idle interval.
The setting is persisted, fetched by workers at startup, and applied live over
their `rpc.offload` subjects. See [the offload contract](../../docs/moments-models.md#offload-api-and-nats-contract).
The default-on `ai.singleBackgroundModel` policy serializes background model
jobs and requires `rpc.unload` acknowledgment before switching model workers,
while consecutive same-worker tasks reuse their model. Media processing is
exempt. Both queue HTTP and NATS entries expose `worker`, shown in the queue UI.
While a model job is active, ordinary gallery searches skip cross-language
translation and semantic ranking and continue with lexical matching; explicit
semantic searches report the model as unavailable.
The AI models page also offers an administrator-only **Offload model** action
for every worker, independent of automatic policies.
Translation and vectors each permit 96 MiB RAM and 1024 MiB swap
(`--memory=96m --memory-swap=1120m`), with slice maxima of 97 MiB RAM
and 1025 MiB swap. Captions retains 128 MiB RAM and 2 GiB swap;
its peak depends on image size. The shared model slice in the 4 GB profile
permits 1280 MiB RAM and caps aggregate swap at 512 MiB. These limits require
workload validation on the target host.
Background vector scans embed visible files whose caption or tags have changed
and galleries whose name, description, or manual tags have changed. Search
reuses the resulting 384-dimensional E5 vectors and reports missing or stale
vectors instead of waiting for them.
Gallery vectors are stored separately from path-keyed image vectors and are
removed when their gallery is deleted. E5 uses query and passage prefixes
and performs local cross-language semantic matching. Search does not rewrite
captions.
Search continues with text matching if the vector service is unavailable,
busy, or fails. Set `embedding_script=` to disable it. Model weights are not
Debian archive packages, so deployment still downloads the model files to the
host paths above. Model setup remains optional and fail-safe.

## Full rescan

A scan resolves album or collection sources through File Service using the
initiating user's access JWT. It deduplicates overlapping paths, extracts each
file through File Service, and builds media-type, extension-based `FILE_TYPE`,
and source-backed tags.
Same-directory, case-sensitive basename pairing between an image and MOV marks
the still as `LIVE_PHOTO` and records its motion path; it never rewrites either
original. Full scans remain on demand. A completed upload made in Moments starts
a single-file metadata update; refreshing `/ls/` does not start one.

By default, queued scans run sequentially. With `allow_parallel_background_tasks=true`
and `ai.singleBackgroundModel=false`,
up to two jobs can run at once, limited to one per gallery and one active job per
model: one caption job and one embedding vector job. Different model jobs
can run together. Semantic search remains available during vector scans; each
embedding request takes a turn between vector batches. A scan accepts at most
10,000 files. Media scans have a 20-minute deadline and caption scans have a
seven-day deadline. Before queueing, Moments verifies the source folder with
the triggering user or service token and exchanges that identity for an Auth Service
path grant scoped to the discovered files. Media metadata and caption image reads
use the same grant. The grant, ordered file list, triggering actor, and caption
force setting are stored in SQLite, so queued media and caption jobs can resume
after a service restart without browser polling. Browser logout does not cancel
an active job. Completion, cancellation, or replacement revokes its grant, with
retry after service restart.
Jobs use `PENDING` while queued and `DISCOVERING` or `RUNNING` after a worker
starts them. The `startedAt` field records when execution began. On restart,
unfinished jobs return to `PENDING` with an interruption reason; their saved
start time remains visible until the retry starts. Unexpected model inference
failures terminate the model service so systemd restarts it; Moments retries
the affected inference after a delay within the operation deadline.
A successful scan reconciles the
gallery's discovered files and shared path-keyed metadata in one SQLite
transaction. A previously linked path absent from discovery is retained unless
File Service confirms it is missing after authorizing its parent directory. A partial
scan leaves previous published results active and reports `PARTIAL`. A cancelled
scan also leaves previous results active. Browser access tokens are not persisted
or logged; the scoped path grant is persisted for restart recovery.
Current Auth behavior keeps an issued access JWT valid until its expiry after
logout; cancelling a running scan is available through the scan DELETE route.
Changing an album source directory or removing a collection reference unlinks
only paths no longer covered by that gallery. Adding a reference keeps existing
links; the owner starts a scan to discover its files. A scan whose source
metadata changes before publication fails
without restoring stale results.

## Storage and operations

The installed configuration is `/etc/lite-nas/moments.conf`. The database
is `/var/lib/lite-nas/moments/moments.db`, and uploaded covers are under
`/var/lib/lite-nas/moments/thumbnails`. Deployment provisions these directories
for the nonroot `lite-nas-moments` account and updates the systemd and AppArmor
write scope. The `[storage] working_dir` setting is a clean absolute host path; it defaults to
`/home` and can be set to a media root such as `/NASPool/Photos`. It controls the
picker's initial directory and does not change File Service authorization. An
album source must differ from this starting directory.

The `[storage] allow_parallel_background_tasks` setting defaults to `false`,
so queued media, caption, and vector jobs execute sequentially. When enabled, up to two
jobs may run at once, with at most one caption job and one vector job active; jobs
for the same gallery remain serialized. Caption and embedding inference use separate
model locks. Semantic search can run during vectorization and takes the embedding
model between vector batches. Media and caption jobs verify their source list
with the initiating user or service token before queueing, then use a durable
exact-path grant for File Service metadata and image reads.

SQLite foreign keys, WAL, and a busy timeout are enabled. The
schema is created idempotently on startup. Deleting a gallery removes its
database links and unshared path metadata while leaving source media on disk.
Existing gallery-scoped media and tags are copied once into `media_files` and
`media_file_tags`, keyed by canonical
source path. `gallery_media` retains gallery membership and the gallery-specific
Live Photo pairing; media dimensions and source tags are read from the shared
file tables. The older gallery tag links remain in place for a reversible
migration but new scans use the shared source tags. Uploads through Moments
refresh a single path and link it into owned collections that already reference
that file or its containing directory.

Back up the database using SQLite's online backup API or a consistent
`VACUUM INTO` snapshot; copying only the main file while WAL has pending writes
is incomplete. Back up the thumbnails directory with the database so stored
asset names remain valid. Restore both while the Moments service is stopped,
then keep ownership with `lite-nas-moments`. Original files require their own
File Service/storage backup policy.
