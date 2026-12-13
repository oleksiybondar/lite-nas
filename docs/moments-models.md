# Moments local models

Moments uses local caption, embedding, and translation models. Its separate Go
media processor extracts existing file metadata without a model. BLIP generates captions for still images;
the configured E5 or EmbeddingGemma model ranks photo search results from text
already attached to those images. The Go Moments API coordinates three Python
services over NATS request/reply. Captions, vectors, and translation run in separate, long-lived
containers, each built from its own architecture-specific Ubuntu 26.04 image.
Missing model weights do not prevent Moments from serving galleries.

For caption inference, Moments sends only the source path and job-scoped grant
to the caption service. The caption service fetches the authorized image from
File Service over NATS in bounded chunks and consumes it for that one inference.
Neither Moments nor the caption service keeps a source-file cache.

| Model                                               | Used when                                       | Input                                                | Saved result                                          |
| --------------------------------------------------- | ----------------------------------------------- | ---------------------------------------------------- | ----------------------------------------------------- |
| BLIP base (`Salesforce/blip-image-captioning-base`) | An owner starts a caption scan                  | One authorized still image at a time                 | A caption keyed by source path                        |
| Multilingual E5 small (`intfloat/multilingual-e5-small`) | A visible gallery search needs semantic ranking | Search text and gallery or image metadata | A 384-value vector keyed by gallery or source path and text hash |
| EmbeddingGemma 300M Q4 (`google/embeddinggemma-300m`) | A visible gallery search needs semantic ranking | Search text, gallery names, descriptions, user tags, image captions, source tags, and person names | A 768-value vector keyed by gallery or source path and text hash |
| OPUS-MT (`Helsinki-NLP/opus-mt-{en,uk,da}` directions) | A gallery translation job runs | Gallery names, descriptions, owner tags, and BLIP captions | Editable gallery text and cached Ukrainian and Danish caption translations |

The translate container uses four local OPUS direction models: Ukrainian to English,
Danish to English, English to Ukrainian, and English to Danish. The original text
remains unchanged. English is the pivot when the original is Ukrainian or Danish.
BLIP captions originate in English; their Ukrainian and Danish translations are
saved by source path. Search matches those translated captions, and photo results
show the version for the selected UI language when it is available. A completed
caption scan queues translation, and a changed BLIP caption invalidates its older
translations before the next translation job runs.
An owner can start `POST /api/galleries/{galleryId}/translations/translate` with
`{"force":true}` to regenerate model values. Manual corrections are retained and
marked for review when their source changes. The normal periodic Moments worker
also queues missing or stale translations every three hours when
`automatic_translations=true`.

## Offline model settings

Administrators enable or disable BLIP captions, OPUS translation, and local
embeddings in **Application settings → AI settings**. The settings are saved
in SQLite and apply to everyone. Disabling a model stops its service and
prevents new inference. Existing captions, translations, and tags remain
available. Keyword search continues when semantic search is disabled.
Upgrades convert any old remote mode to disabled and remove the saved
provider connection.

Gallery owners can generate, regenerate, and translate captions for indexed
photos. In an album, contributors can use those actions on their own uploads.
Moments checks the contributor’s Unix file ownership through File Service.
Caption translation generates Danish and Ukrainian text. The viewer refreshes
the caption in the current UI language when the job finishes.

The photo menu offers **Delete file** to the album owner and to contributors
for their own uploads. Confirmation removes the selected original from
storage and clears its gallery entries. File Service enforces its delete
policy and the requester’s Unix access to the parent directory. Configure
the album’s upload directories so the album owner can delete files uploaded
by other members.

## AI input validation

Moments validates the request shape, operation, authorized source, language,
model, and size at the relevant boundary. Caption workers receive a bounded
image or a validated job grant and source path. Translation and embedding
workers receive bounded UTF-8 text. Text permits ordinary punctuation and
multilingual characters. Invalid encoding and control characters outside
prose whitespace are rejected.

Local worker commands use fixed executables and argument lists. The scripts
come from service configuration, and inference data is passed as JSON over
NATS or standard input. SQLite binds source text and model results as values.
The translation code selects table and column names from its own field
allowlist. The browser renders captions as React text and validates their
length and encoding before display.

Moments treats NATS worker replies as untrusted. It rejects oversized replies,
duplicate or unexpected fields, invalid text, unsupported languages or model
identities, and vectors with the wrong count or dimensions. Before writing,
Moments verifies the result again against the registered field or job. Caption
translations must still match the original caption. Embeddings are stored with
local model provenance. Invalid replies leave previous results in place.

## Installation and offline use

The model switches and media processor default to disabled. The media processor
has its own switch under **Application settings → Auxiliary services**.
Disabling it skips metadata extraction after uploads and pauses queued media
scans. Moments and its auxiliary units are excluded from Service Watchdog.

Deployment creates a stopped container for each auxiliary service image so
`docker image prune -a` considers that image in use. LiteNAS container pruning
keeps these references. For host-level Docker cleanup, use
`docker system prune -a --filter 'label!=org.lite-nas.moments.model-image'`
to retain the stopped references.

The Debian package contains one compressed Docker archive for its target
architecture (`amd64` or `arm64`). It includes the separately tagged Moments API,
media processor, captions, vectors, and translate service images. The API and
media processor inherit the internal `lite-nas/lite-nas-base` Go runtime image.
Vectors inherits the shared Python/ONNX
base; captions and translate inherit a shared PyTorch layer on top of that base.
The base and PyTorch images are build-only tags and are removed before export;
their shared layers remain in the service image archive. Post-install loads the
service images locally, so model services do not
pull images at runtime. The shared image
archive is compressed with zstd's maximum level (`--ultra -22`) to reduce the
Debian package size. On the target, zstd decompression uses one thread, keeping
the decompressor below a 200% CPU ceiling; it also runs with idle I/O priority
and low scheduling priority. The import completes before services can start.
Child images contain only their service additions and no weights. The Go base
defines the internal `lite-nas` account (UID/GID 10001). The media processor
runs as that account; the API container uses the dedicated host Moments UID so
its database stays owned by the service account. The model containers also run
without root. Each container drops Linux capabilities, uses a read-only root
filesystem and a separate AppArmor profile, and mounts only its required data
and credentials. The root-owned systemd units invoke the Docker daemon; the
application processes inside the containers run without root. The child images are tagged
`lite-nas/moments:<package-version>`,
`lite-nas/moments-media-processor:<package-version>`,
`lite-nas/moments-captions:<package-version>`,
`lite-nas/moments-vectors:<package-version>`, and
`lite-nas/moments-translate:<package-version>` on the build host and keep those
tags when loaded on the target. Debian version
characters that Docker tags do not accept (`~`, `+`, and `:`) become `-`; the
package records each resulting tag for its systemd unit.

One-shot commands in the versioned images download and verify pinned model
files into the existing host locations. The BLIP files are installed at
`/usr/local/lib/lite-nas/moments/blip-model`; E5's ONNX model is installed at
`/usr/local/lib/lite-nas/moments/e5-model`; EmbeddingGemma's Q4 ONNX model and
tokenizer are installed at
`/usr/local/lib/lite-nas/moments/embeddinggemma-model`. OPUS directions are installed under
`/usr/local/lib/lite-nas/moments/opus-model/{en-uk,uk-en,en-da,da-en}`. The ONNX export is
published by ONNX Community from [Google DeepMind's EmbeddingGemma
weights](https://huggingface.co/google/embeddinggemma-300m). It is quantized for
CPU inference and occupies about 220 MB with its tokenizer. The model is
provided under [Google's Gemma terms](https://ai.google.dev/gemma/terms). Model
files are owned by root and readable only by their corresponding model service
group. A later
deployment reuses verified files. BLIP can also relocate an older verified copy
from `/var/lib/lite-nas/moments/blip-model`; a cross-filesystem relocation needs
one local copy.

The production ZFS dataset mounted at `/usr/local/lib/lite-nas/moments` remains
the source of truth for all weights. The captions and translate containers mount only their
respective BLIP and OPUS weights read-only. The vectors container can write only to its two ONNX model
directories so it can stage upstream updates; the systemd unit and AppArmor
profile keep those write permissions inside its model paths. Weights are never
copied into an image.

An administrator can request an embedding upgrade from the AI models page. The
Moments API sends `moments.vectors.rpc.upgrade` over NATS. The vectors service
resolves the public model repository's latest `main` revision to an immutable
commit, downloads only allowlisted files into a version directory, and checks
file types and sizes, tokenizer loading, ONNX Runtime session creation, and
real normalized-vector inference. It changes the `active` symlink only after
those checks pass. The service continues using the old in-memory model during
download and validation. BLIP does not expose this operation because it runs as
a PyTorch model, not an ONNX model.

The containers set `HF_HUB_OFFLINE=1` and `TRANSFORMERS_OFFLINE=1`; inference
loads only local files. Downloads happen during model setup or an explicit
administrator upgrade, not during a caption scan or search. Model installation
is optional: without BLIP, caption jobs fail and existing captions remain;
without the selected embedding model, search continues with text matching.

The existing script settings still enable or disable the corresponding model
service in `/etc/lite-nas/moments.conf`:

```ini
caption_script=/usr/share/lite-nas/moments/caption_image.py
embedding_script=/usr/share/lite-nas/moments/embed_text.py
embedding_model=e5
automatic_captions=true
automatic_vectors=true
```

An empty `caption_script` disables BLIP; an empty `embedding_script` disables
semantic search. The normal local deployment entry point is
`./scripts/deploy-moments.sh` (run with the repository's deployment privileges).
Its model setup failure is reported as a warning and does not stop deployment.
Set `automatic_captions=false` to stop unattended caption jobs and
`automatic_vectors=false` to stop periodic and gallery-save
vector jobs. Both settings default to `true` when omitted. Manual caption and
vector scan actions remain available. Restart Moments after changing the file.

## Caption jobs

The owner starts `POST /api/galleries/{galleryId}/caption-scans` with
`{"force":false}` to skip files that already have captions, or `{"force":true}`
to regenerate them. `GET /api/scans/{scanId}` reports progress and
`DELETE /api/scans/{scanId}` cancels the job. Captions are shared by galleries
that link the same physical file. BLIP is prompted to name the main visible
subject; species or other detailed identification is best effort.

When `automatic_captions` is enabled, an hourly worker also attempts missing captions, one gallery at a time when no
other scan is active. It reads each source through File Service using a Moments
service token. File Service applies that account's read scope and filesystem
permissions; inaccessible images are skipped and may still be captioned by an
owner-started scan. Automatic jobs and manual jobs share the scan history.

For an owner-started job, Moments fixes an ordered list of up to 10,000 linked image paths
and asks Auth Service over NATS for an opaque grant limited to those paths and
File Service reads. File Service validates the grant with Auth Service for each
source read, then applies the user's current RBAC and filesystem permissions.
The grant lasts at most seven days. Browser logout does not stop a running job;
the grant cannot authorize other APIs or file mutations. Auth Service stores
only a hash of the grant. Moments stores the grant and source list in its SQLite
database so a service restart can resume the job. The grant is revoked when the
job finishes or is cancelled, with cleanup retried after a restart.

SQLite has a `resume_pending` flag for active caption jobs. The worker saves
each successful caption immediately, but checkpoints progress counters after
ten images or thirty minutes and at job end. A restart resumes from the last
counter checkpoint and can repeat images processed after it. Old active jobs
without a saved grant cannot resume. Media scans have a separate 20-minute
deadline and still use an in-memory user token; their interrupted jobs fail on
restart. Completing a manually started scan does not start another job type.
The periodic background pass independently schedules enabled media, caption,
translation, and vector work. A scheduling failure for one gallery or job kind
is logged and does not stop other galleries from entering the queue.
The gallery bulk action submits one durable batch in media, caption,
translation, then vector order. Moments starts each step after the previous
step finishes, even when that step fails. The batch continues after the browser
closes. Caption access uses a seven-day grant issued from the owner's access
token for the source paths visible when the batch was submitted. File Service
rechecks current RBAC and filesystem access for every read. The batch status
endpoint reports all planned, pending, running, and finished steps.

Moments owns the task queue and records vector and translation jobs in its
SQLite database. On an API restart, unfinished jobs return to the queue with
their original IDs and start again; saved vectors and translations are checked
before new results are written. Queued model jobs wait for their model service
to report ready. If a model service restarts during inference, Moments retries
the request within that operation's deadline. systemd restarts a crashed model
container independently of the Moments API.

BLIP reads a source through File Service into bounded Moments memory, then sends
it over NATS as ordered 8 MiB chunks. The NATS server's 16 MiB message limit is
unchanged; base64 encoding keeps each request below that limit. The Python
service accepts one in-flight upload, caps the full source at 64 MiB, and drops
incomplete uploads after five minutes. The completed image is decoded with a
100 million pixel limit and reduced to a 1024-pixel thumbnail before inference.
Embedding RPCs carry at most 512 texts each; Python runs those in model batches
of 16. The caption job deadline is seven days.

## Semantic search

For multiword or non-Latin `q`, Moments tries ranking galleries and image matches
with the selected embedding model. A single Latin word uses text matching first and tries semantic
ranking only when text matching finds no results. Album and collection names,
descriptions, and user tags are embedded directly; image captions are not required
for translated gallery metadata search. The worker receives bounded text, never original image bytes,
paths, tokens, or database handles. It processes up to 10,000 visible image
candidates in batches of 16 and has a 180-second request deadline. Moments
stores vectors for the model revision and the hash of the source text. When
`automatic_vectors` is enabled, a vector job starts after a gallery save or
manual caption scan, and the hourly worker refreshes missing or stale vectors.
Owners can also start `POST /api/galleries/{galleryId}/vector-scans` and monitor
or cancel the job through the scan routes. Search embeds only the query and
uses saved vectors. Gallery and photo ranking reuse one query embedding within
the same gallery-list request. Until all eligible vectors are ready, it falls back to
ordinary text matching without translation. Query text uses `task: search result |
query:` and image text uses `title: none | text:`, as required by the model's
retrieval prompts.
Ukrainian spellings of Latin gallery names and user tags also use direct
transliteration matching: `демо` finds `Demo` even if the model is unavailable.

## Resource and storage limits

The Moments API remains a systemd service. The Captions container has 300 MiB
of RAM and up to 3 GiB of swap. Translate has 300 MiB of RAM and Vectors
has 400 MiB of RAM, each with up to 1 GiB of swap. Each model container
has a one-CPU limit, no added capabilities, a read-only root filesystem,
and a 128 MiB private `/tmp`. The shared Moments model lock
serializes caption and vector inference. Model weights remain at their existing
host paths; captions mounts them read-only, while vectors can write only inside
its two model directories for validated upgrades. Caption bytes travel through
memory and NATS, not disk. SQLite stores derived captions, vectors, job state,
and the fixed caption source list on persistent storage.

For a failed job, inspect its scan status and the Moments service journal:

```sh
systemctl status lite-nas-moments lite-nas-moments-captions lite-nas-moments-vectors
journalctl -u lite-nas-moments-captions -u lite-nas-moments-vectors -b
```

An unavailable BLIP worker produces a failed caption job while existing
captions remain. A rejected or expired grant fails the job. Embedding model
failures leave normal text search available. Device-level memory peaks and SQLite write
volume should be measured with a real caption job; unit tests do not establish
those hardware limits.
