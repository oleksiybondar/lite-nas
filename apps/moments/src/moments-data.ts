import { directoryListingSchema, fileServicePath, hostPathSchema } from "@lite-nas/file-browser";
import { type Language, languageSchema, loadLocalLanguage } from "@lite-nas/language";
import { z } from "zod";
import { momentsApiPath, request } from "./api";

import {
  activeGalleryScansSchema,
  collectionReferencesSchema,
  createGallerySchema,
  friendInputSchema,
  friendPageQuerySchema,
  friendPageSchema,
  friendsSchema,
  type GalleryRecord,
  type GalleryScan,
  type GalleryScanBatch,
  type GalleryTranslations,
  galleryListSchema,
  galleryMediaCaptionPageSchema,
  galleryScanBatchSchema,
  galleryScanKindSchema,
  galleryScanSchema,
  galleryScansSchema,
  gallerySchema,
  gallerySearchSchema,
  galleryTranslationsSchema,
  locationSuggestionsSchema,
  shareUsernameSchema,
  type TagTranslations,
  tagTranslationsSchema,
  updateGallerySchema,
  userTagInputSchema,
  userTagsSchema,
} from "./schemas";

/** Validates one durable batch request at the API adapter boundary. */
const galleryScanBatchInputSchema = z.object({
  media: z.boolean(),
  caption: z.boolean(),
  translation: z.boolean(),
  vector: z.boolean(),
  forceCaption: z.boolean(),
  forceTranslation: z.boolean(),
});

/** Returns the signed-in user's saved contacts without resolving account existence. */
export async function listFriends(): Promise<z.infer<typeof friendsSchema>["items"]> {
  const firstPage = await listFriendsPage(1, 500, "");
  const items = [...firstPage.items];
  for (let page = 2; page <= firstPage.metadata.total_pages; page += 1) {
    items.push(...(await listFriendsPage(page, 500, "")).items);
  }
  return friendsSchema.parse({ items }).items;
}

/** Queues the offline translation pass with the same force policy as caption scans. */
export async function startTranslationScan(
  galleryId: string,
  force: boolean,
  path?: string,
): Promise<GalleryScan> {
  return galleryScanSchema.parse(
    await readJson(
      momentsApiPath(`/api/galleries/${z.uuid().parse(galleryId)}/translations/translate`),
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          force: z.boolean().parse(force),
          path: path === undefined ? undefined : hostPathSchema.parse(path),
        }),
      },
    ),
  );
}

/** Loads source languages and saved manual or model gallery text. */
export async function loadGalleryTranslations(galleryId: string): Promise<GalleryTranslations> {
  return galleryTranslationsSchema.parse(
    await readJson(momentsApiPath(`/api/galleries/${z.uuid().parse(galleryId)}/translations`)),
  );
}

/** Saves one or both human-corrected fields in a target language. */
export async function saveGalleryTranslation(
  galleryId: string,
  language: Language,
  values: { name?: string; description?: string },
): Promise<GalleryTranslations> {
  const parsed = z
    .object({
      name: z.string().min(1).max(160).optional(),
      description: z.string().max(4000).optional(),
    })
    .refine((value) => value.name !== undefined || value.description !== undefined)
    .parse(values);
  return galleryTranslationsSchema.parse(
    await readJson(
      momentsApiPath(
        `/api/galleries/${z.uuid().parse(galleryId)}/translations/${languageSchema.parse(language)}`,
      ),
      {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(parsed),
      },
    ),
  );
}

/** Loads all stored language values for one gallery-owned tag. */
export async function loadTagTranslations(
  galleryId: string,
  tagId: string,
): Promise<TagTranslations> {
  return tagTranslationsSchema.parse(
    await readJson(
      momentsApiPath(
        `/api/galleries/${z.uuid().parse(galleryId)}/user-tags/${z.uuid().parse(tagId)}/translations`,
      ),
    ),
  );
}

/** Saves a human-corrected tag translation. */
export async function saveTagTranslation(
  galleryId: string,
  tagId: string,
  language: Language,
  value: string,
): Promise<void> {
  await readJson(
    momentsApiPath(
      `/api/galleries/${z.uuid().parse(galleryId)}/user-tags/${z.uuid().parse(tagId)}/translations/${languageSchema.parse(language)}`,
    ),
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ value: z.string().min(1).max(160).parse(value) }),
    },
  );
}

/** Returns one server-filtered page of saved contacts with validated pagination. */
export async function listFriendsPage(
  page: number,
  size: number,
  q: string,
): Promise<z.infer<typeof friendPageSchema>> {
  const parsed = friendPageQuerySchema.parse({ page, size, q });
  const query = new URLSearchParams({
    page: String(parsed.page),
    size: String(parsed.size),
  });
  if (parsed.q) query.set("q", parsed.q);
  return friendPageSchema.parse(await readJson(`${momentsApiPath("/api/friends")}?${query}`));
}

/** Saves a login and optional display names in the caller's private friend list. */
export async function saveFriend(friend: z.input<typeof friendInputSchema>): Promise<void> {
  const parsed = friendInputSchema.parse(friend);
  const response = await request(
    `${momentsApiPath("/api/friends")}/${encodeURIComponent(parsed.username)}`,
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        firstName: parsed.firstName,
        lastName: parsed.lastName,
        nickname: parsed.nickname,
      }),
    },
  );
  if (!response.ok) throw new Error(`Moments request failed (HTTP ${response.status}).`);
}

/** Removes one saved login from the caller's private friend list. */
export async function removeFriend(username: string): Promise<void> {
  const parsed = friendInputSchema.shape.username.parse(username);
  const response = await request(
    `${momentsApiPath("/api/friends")}/${encodeURIComponent(parsed)}`,
    { method: "DELETE" },
  );
  if (!response.ok) throw new Error(`Moments request failed (HTTP ${response.status}).`);
}

/** Reads an eligible cross-user avatar; all non-success responses share the same empty result. */
export async function loadFriendAvatar(username: string): Promise<Blob | null> {
  const login = friendInputSchema.shape.username.parse(username);
  const response = await request(`/f/home/${encodeURIComponent(login)}/.lite-nas/avatar.image`);
  if (!response.ok) return null;
  const blob = await response.blob();
  return blob.type === "image/png" || blob.type === "image/jpeg" ? blob : null;
}

/** Reads a protected JSON response through the shared session renewal path. */
async function readJson(path: string, init?: RequestInit): Promise<unknown> {
  const response = await request(path, init);
  if (!response.ok) throw new Error(`Moments request failed (HTTP ${response.status}).`);
  return response.json();
}

/** Encodes validated gallery filters using repeated values where supported. */
function appendGalleryFilters(
  query: URLSearchParams,
  filters: z.infer<typeof gallerySearchSchema>,
): void {
  for (const [key, value] of Object.entries(filters)) {
    if (typeof value === "string") query.set(key, value);
  }
  for (const mediaType of filters.mediaType ?? []) query.append("mediaType", mediaType);
}

/** Encodes validated semantic-search controls for the galleries API. */
function appendGallerySearchOptions(
  query: URLSearchParams,
  options: {
    searchMode?: "literal" | "semantic";
    searchThreshold?: number;
    includeLiteral?: boolean;
  },
): void {
  if (options.searchMode)
    query.set("searchMode", z.enum(["literal", "semantic"]).parse(options.searchMode));
  if (options.searchThreshold !== undefined)
    query.set("searchThreshold", String(z.number().min(-1).max(1).parse(options.searchThreshold)));
  if (options.includeLiteral === true) query.set("includeLiteral", "true");
}

/** Returns a page of known visible places whose folded names start with the prefix. */
export async function listKnownLocations(
  prefix: string,
  offset: number,
  signal?: AbortSignal,
): Promise<z.infer<typeof locationSuggestionsSchema>> {
  const query = new URLSearchParams({
    prefix: z.string().trim().max(160).parse(prefix),
    offset: String(z.number().int().nonnegative().max(100000).parse(offset)),
    limit: "25",
  });
  return locationSuggestionsSchema.parse(
    await readJson(`${momentsApiPath("/api/locations")}?${query}`, { signal }),
  );
}

/** Returns one page of galleries visible to the signed-in user. */
export async function listGalleries(
  page: number,
  ownerId?: string,
  filters: z.input<typeof gallerySearchSchema> = {},
  options: {
    mediaOffset?: number;
    resultCategory?: "both" | "gallery" | "photo";
    signal?: AbortSignal;
    disableE5Vectors?: boolean;
    lang?: Language;
    searchMode?: "literal" | "semantic";
    searchThreshold?: number;
    includeLiteral?: boolean;
  } = {},
): Promise<z.infer<typeof galleryListSchema>> {
  const parsedPage = z.number().int().positive().max(100000).parse(page);
  const query = new URLSearchParams({
    page: String(parsedPage),
    size: "50",
    lang: languageSchema.parse(options.lang ?? loadLocalLanguage()),
  });
  if (ownerId) query.set("ownerId", z.string().min(1).max(160).parse(ownerId));
  if (options.mediaOffset !== undefined)
    query.set(
      "mediaOffset",
      String(z.number().int().nonnegative().max(100000).parse(options.mediaOffset)),
    );
  if (options.resultCategory !== undefined)
    query.set("resultCategory", z.enum(["both", "gallery", "photo"]).parse(options.resultCategory));
  if (options.disableE5Vectors === true) query.set("disableE5Vectors", "true");
  appendGallerySearchOptions(query, options);
  appendGalleryFilters(query, gallerySearchSchema.parse(filters));
  return galleryListSchema.parse(
    await readJson(`${momentsApiPath("/api/galleries")}?${query}`, { signal: options.signal }),
  );
}

/** Loads one gallery after validating its identifier. */
export async function getGallery(
  id: string,
  lang: Language = loadLocalLanguage(),
): Promise<GalleryRecord> {
  return gallerySchema.parse(
    await readJson(
      `${momentsApiPath(`/api/galleries/${z.uuid().parse(id)}`)}?lang=${languageSchema.parse(lang)}`,
    ),
  );
}

/** Starts an owner-requested full media scan and returns its durable job. */
export async function startGalleryScan(galleryId: string): Promise<GalleryScan> {
  return galleryScanSchema.parse(
    await readJson(momentsApiPath(`/api/galleries/${z.uuid().parse(galleryId)}/scans`), {
      method: "POST",
    }),
  );
}

/** Submits one durable owner batch with independent ordered scan kinds. */
export async function startGalleryScanBatch(
  galleryId: string,
  selection: {
    media: boolean;
    caption: boolean;
    translation: boolean;
    vector: boolean;
    forceCaption: boolean;
    forceTranslation: boolean;
  },
): Promise<GalleryScanBatch> {
  return galleryScanBatchSchema.parse(
    await readJson(momentsApiPath(`/api/galleries/${z.uuid().parse(galleryId)}/scan-batches`), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(galleryScanBatchInputSchema.parse(selection)),
    }),
  );
}

/** Loads the current result for one durable batch. */
export async function getGalleryScanBatch(batchId: string): Promise<GalleryScanBatch> {
  return galleryScanBatchSchema.parse(
    await readJson(momentsApiPath(`/api/scan-batches/${z.uuid().parse(batchId)}`)),
  );
}

/** Loads the latest owner batch for a gallery, if one exists. */
export async function latestGalleryScanBatch(galleryId: string): Promise<GalleryScanBatch | null> {
  try {
    return galleryScanBatchSchema.parse(
      await readJson(
        momentsApiPath(`/api/galleries/${z.uuid().parse(galleryId)}/scan-batches/latest`),
      ),
    );
  } catch (error) {
    if (error instanceof Error && error.message.includes("404")) return null;
    throw error;
  }
}

/** Starts a caption-only scan, optionally replacing saved captions. */
export async function startCaptionScan(
  galleryId: string,
  force: boolean,
  path?: string,
): Promise<GalleryScan> {
  return galleryScanSchema.parse(
    await readJson(momentsApiPath(`/api/galleries/${z.uuid().parse(galleryId)}/caption-scans`), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        force: z.boolean().parse(force),
        path: path === undefined ? undefined : hostPathSchema.parse(path),
      }),
    }),
  );
}

/** Starts a background pass that refreshes missing gallery and image search vectors. */
export async function startVectorScan(galleryId: string): Promise<GalleryScan> {
  return galleryScanSchema.parse(
    await readJson(momentsApiPath(`/api/galleries/${z.uuid().parse(galleryId)}/vector-scans`), {
      method: "POST",
    }),
  );
}

/** Permanently deletes one album original through the server-authorized path. */
export async function deleteAlbumFile(galleryId: string, path: string): Promise<void> {
  const response = await request(
    momentsApiPath(`/api/galleries/${z.uuid().parse(galleryId)}/album-files`),
    {
      method: "DELETE",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ path: hostPathSchema.parse(path) }),
    },
  );
  if (!response.ok) throw new Error(`Moments request failed (HTTP ${response.status}).`);
}

/** Publishes metadata for one completed browser upload without replacing other files. */
export async function scanUploadedMedia(galleryId: string, path: string): Promise<void> {
  const response = await request(
    momentsApiPath(`/api/galleries/${z.uuid().parse(galleryId)}/media-metadata`),
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ path: hostPathSchema.parse(path) }),
    },
  );
  if (!response.ok) throw new Error(`Moments request failed (HTTP ${response.status}).`);
}

/** Reads published captions and tags for media linked to one visible gallery. */
export async function listGalleryMediaDetails(
  galleryId: string,
  language: Language = loadLocalLanguage(),
  signal?: AbortSignal,
): Promise<Map<string, { caption: string | null; tags: { category: string; value: string }[] }>> {
  const id = z.uuid().parse(galleryId);
  const details = new Map<
    string,
    { caption: string | null; tags: { category: string; value: string }[] }
  >();
  const limit = 100;
  let offset = 0;
  let total: number;
  do {
    const query = new URLSearchParams({
      lang: languageSchema.parse(language),
      limit: String(limit),
      offset: String(offset),
    });
    const page = galleryMediaCaptionPageSchema.parse(
      await readJson(momentsApiPath(`/api/galleries/${id}/media-metadata?${query}`), { signal }),
    );
    for (const item of page.items)
      details.set(item.path, { caption: item.caption, tags: item.tags });
    if (page.items.length === 0) break;
    offset += page.items.length;
    total = page.total;
  } while (offset < total);
  return details;
}

/** Reads the most recent owner-visible scan job for a gallery. */
export async function latestGalleryScan(
  galleryId: string,
  kind: GalleryScan["kind"] = "MEDIA",
): Promise<GalleryScan | null> {
  const result = galleryScansSchema.parse(
    await readJson(
      momentsApiPath(
        `/api/galleries/${z.uuid().parse(galleryId)}/scans?limit=1&kind=${galleryScanKindSchema.parse(kind)}`,
      ),
    ),
  );
  return result.items[0] ?? null;
}

/** Polls one scan and refreshes its owner-visible progress. */
export async function getGalleryScan(scanId: string, signal?: AbortSignal): Promise<GalleryScan> {
  return galleryScanSchema.parse(
    await readJson(momentsApiPath(`/api/scans/${z.uuid().parse(scanId)}`), { signal }),
  );
}

/** Reads all in-flight jobs owned by the signed-in user. */
export async function listActiveGalleryScans(signal?: AbortSignal) {
  return activeGalleryScansSchema.parse(
    await readJson(momentsApiPath("/api/scans/active"), { signal }),
  ).items;
}

/** Requests cancellation of an owner-started scan. */
export async function cancelGalleryScan(scanId: string): Promise<GalleryScan> {
  return galleryScanSchema.parse(
    await readJson(momentsApiPath(`/api/scans/${z.uuid().parse(scanId)}`), {
      method: "DELETE",
    }),
  );
}

/** Creates an album or collection from a validated form payload. */
export async function createGallery(
  input: z.input<typeof createGallerySchema>,
): Promise<GalleryRecord> {
  const body = createGallerySchema.parse(input);
  return gallerySchema.parse(
    await readJson(momentsApiPath("/api/galleries"), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }),
  );
}

/** Changes owner-editable metadata for one gallery. */
export async function updateGallery(
  id: string,
  input: z.input<typeof updateGallerySchema>,
): Promise<GalleryRecord> {
  return gallerySchema.parse(
    await readJson(momentsApiPath(`/api/galleries/${z.uuid().parse(id)}`), {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(updateGallerySchema.parse(input)),
    }),
  );
}

/** Deletes an owned gallery record while leaving its original media files untouched. */
export async function deleteGallery(id: string): Promise<void> {
  const galleryId = z.uuid().parse(id);
  const response = await request(momentsApiPath(`/api/galleries/${galleryId}`), {
    method: "DELETE",
  });
  if (!response.ok) throw new Error(`Moments request failed (HTTP ${response.status}).`);
}

/** Loads only owner-editable tags, excluding scan-derived metadata. */
export async function listUserTags(id: string): Promise<z.infer<typeof userTagsSchema>["items"]> {
  return userTagsSchema.parse(
    await readJson(momentsApiPath(`/api/galleries/${z.uuid().parse(id)}/user-tags`)),
  ).items;
}

/** Adds a user tag to an owned gallery. */
export async function addUserTag(id: string, value: string): Promise<void> {
  await readJson(momentsApiPath(`/api/galleries/${z.uuid().parse(id)}/user-tags`), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(userTagInputSchema.parse({ value })),
  });
}

/** Removes one owner-editable tag from a gallery. */
export async function removeUserTag(id: string, tagId: string): Promise<void> {
  const response = await request(
    momentsApiPath(`/api/galleries/${z.uuid().parse(id)}/user-tags/${z.uuid().parse(tagId)}`),
    { method: "DELETE" },
  );
  if (!response.ok) throw new Error(`Tag removal failed (HTTP ${response.status}).`);
}

/** Resolves a login name in RBAC and shares one owned gallery with its stable UID. */
export async function shareGalleryByUsername(id: string, username: string): Promise<void> {
  await readJson(momentsApiPath(`/api/galleries/${z.uuid().parse(id)}/shares`), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(shareUsernameSchema.parse({ username })),
  });
}

/** Returns explicit collection file and directory memberships. */
export async function listReferences(
  id: string,
): Promise<z.infer<typeof collectionReferencesSchema>["items"]> {
  const body = await readJson(momentsApiPath(`/api/collections/${z.uuid().parse(id)}/references`));
  return collectionReferencesSchema.parse(body).items;
}

/** Adds or removes a file from an owned collection. */
export async function changeCollectionFile(id: string, path: string, add: boolean): Promise<void> {
  const response = await request(momentsApiPath(`/api/collections/${z.uuid().parse(id)}/files`), {
    method: add ? "POST" : "DELETE",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ path: hostPathSchema.parse(path) }),
  });
  if (!response.ok) throw new Error(`Collection update failed (HTTP ${response.status}).`);
}

/** Adds an authorized folder to an owned collection. */
export async function addCollectionDirectory(id: string, path: string): Promise<void> {
  await readJson(momentsApiPath(`/api/collections/${z.uuid().parse(id)}/directories`), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ path: hostPathSchema.parse(path) }),
  });
}

/** Removes one directory membership while leaving the source album untouched. */
export async function removeCollectionDirectory(id: string, path: string): Promise<void> {
  await readJson(momentsApiPath(`/api/collections/${z.uuid().parse(id)}/directories`), {
    method: "DELETE",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ path: hostPathSchema.parse(path) }),
  });
}

/** Publishes a generated PNG or JPEG as an owned gallery's cover image. */
export async function saveGalleryThumbnail(id: string, image: Blob): Promise<GalleryRecord> {
  if (
    !(
      ["image/png", "image/jpeg"].includes(image.type) &&
      image.size > 0 &&
      image.size <= 20 * 1024 * 1024
    )
  ) {
    throw new Error("Thumbnail must be a PNG or JPEG up to 20 MB.");
  }
  return gallerySchema.parse(
    await readJson(momentsApiPath(`/api/galleries/${z.uuid().parse(id)}/thumbnail/image`), {
      method: "PUT",
      headers: { "Content-Type": image.type },
      body: image,
    }),
  );
}

/** Selects an authorized NAS image as a gallery's cover source. */
export async function chooseGalleryThumbnailPath(id: string, path: string): Promise<GalleryRecord> {
  return gallerySchema.parse(
    await readJson(momentsApiPath(`/api/galleries/${z.uuid().parse(id)}`), {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ thumbnailPath: hostPathSchema.parse(path) }),
    }),
  );
}

/** Resolves a gallery's source files with the caller's File Service permissions. */
// biome-ignore lint/complexity/noExcessiveCognitiveComplexity: album directories and collection references are resolved under one access path.
export async function galleryFiles(gallery: GalleryRecord, signal: AbortSignal): Promise<string[]> {
  const directories: string[] = [];
  const files: string[] = [];
  if (gallery.type === "ALBUM") {
    if (gallery.uploadDirectory) directories.push(gallery.uploadDirectory);
  } else {
    for (const reference of await listReferences(gallery.id)) {
      if (reference.type === "FILE") files.push(reference.path);
      else directories.push(reference.path);
    }
  }
  for (const directory of directories) {
    const body = await readJson(`${fileServicePath("/ls", directory)}?recursive&files-only`, {
      signal,
    });
    const listing = directoryListingSchema.parse(body);
    files.push(...listing.filter((entry) => entry.kind === "file").map((entry) => entry.path));
  }
  return [...new Set(files)].map((path) => hostPathSchema.parse(path));
}
