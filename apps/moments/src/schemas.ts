import { hostPathSchema } from "@lite-nas/file-browser";
import { z } from "zod";
import { galleryLayoutModeSchema } from "./GalleryLayout";

/** Captions are plain text rendered by React and carry only prose whitespace. */
const captionTextSchema = z
  .string()
  .max(4096)
  .refine((value) =>
    Array.from(value).every((character) => {
      const code = character.codePointAt(0) ?? 0;
      return (
        code === 9 ||
        code === 10 ||
        code === 13 ||
        (code >= 32 && (code < 127 || code > 159) && (code < 0xd800 || code > 0xdfff))
      );
    }),
  );

/** Credentials accepted by the shared LiteNAS login contract. */
export const loginSchema = z.object({
  login: z
    .string()
    .min(1)
    .regex(/^(?:[A-Za-z0-9._-]+|[^@\s]+@[^@\s]+\.[^@\s]+)$/),
  password: z.string().min(1).max(4096),
});

/** Verified current-user response from the Moments auth API. */
export const meSchema = z.object({
  data: z.object({
    authenticated: z.literal(true),
    auth_type: z.string(),
    user: z.object({
      id: z.string(),
      login: z.string(),
      full_name: z.string().optional(),
      avatar_url: z.string().optional(),
    }),
    roles: z.array(z.string()),
    scopes: z.array(z.string()),
  }),
});

/** Session envelope returned after login or refresh. */
export const sessionSchema = z.object({
  data: z.object({
    authenticated: z.literal(true),
    user: z.object({ id: z.string() }),
    redirect_to: z.string().max(2048).optional(),
  }),
});

/** Current user's validated browser profile. */
export type Me = z.infer<typeof meSchema>["data"];

/** Runtime contract for the authenticated Moments picker configuration. */
export const momentsConfigSchema = z.object({ workingDir: hostPathSchema });

/** Runtime model worker facts returned by the administrator model API. */
export const aiModelStatusSchema = z.object({
  id: z.enum(["caption", "embedding", "translate"]),
  name: z.string(),
  status: z.enum(["running", "failed", "disabled"]),
  version: z.string().optional(),
  variant: z.string().optional(),
  processes: z.number().int().nonnegative(),
  configured: z.boolean(),
  lastError: z.string().optional(),
  reloadSupported: z.boolean(),
  upgradeSupported: z.boolean().default(false),
  upgradeStatus: z
    .preprocess((value) => (value === "" ? "idle" : value), z.enum(["idle", "upgrading", "failed"]))
    .default("idle"),
  upgradeError: z.string().optional(),
});

/** Validated response containing every configured Moments model worker. */
export const aiModelsSchema = z.object({ models: z.array(aiModelStatusSchema) });
export type AIModelStatus = z.infer<typeof aiModelStatusSchema>;

/** Administrator-visible in-memory Moments background queue snapshot. */
export const momentsQueueSchema = z.object({
  items: z.array(
    z.object({
      id: z.string(),
      galleryId: z.string(),
      galleryName: z.string(),
      type: z.string(),
      worker: z.enum(["captions", "vectors", "translate", "media"]),
      user: z.string(),
      force: z.boolean().default(false),
      createdAt: z.string(),
    }),
  ),
  running: z
    .array(
      z.object({
        id: z.string(),
        galleryId: z.string(),
        galleryName: z.string(),
        type: z.string(),
        worker: z.enum(["captions", "vectors", "translate", "media"]),
        user: z.string(),
        force: z.boolean().default(false),
        createdAt: z.string(),
      }),
    )
    .optional(),
});
export type MomentsQueue = z.infer<typeof momentsQueueSchema>;

/** Gallery metadata returned by list, detail, and create routes. */
export const gallerySchema = z.object({
  id: z.uuid(),
  type: z.enum(["ALBUM", "COLLECTION"]),
  name: z.string().min(1),
  description: z.string(),
  originalName: z.string().optional(),
  originalDescription: z.string().optional(),
  nameLanguage: z.enum(["", "en", "uk", "da"]).optional(),
  descriptionLanguage: z.enum(["", "en", "uk", "da"]).optional(),
  ownerId: z.string().min(1),
  visibility: z.enum(["PRIVATE", "PUBLIC"]),
  uploadDirectory: hostPathSchema.nullable(),
  wallRenderStrategy: galleryLayoutModeSchema,
  thumbnailImageUrl: z.string().startsWith("/api/galleries/").nullable(),
  thumbnailPath: hostPathSchema.nullable(),
  createdAt: z.string(),
  updatedAt: z.string(),
  tags: z
    .array(
      z.object({
        id: z.uuid(),
        type: z.enum(["AUTO", "USER"]),
        category: z.string(),
        value: z.string(),
        originalValue: z.string().optional(),
        sourceLanguage: z.enum(["en", "uk", "da"]).optional(),
        count: z.number().int().nonnegative(),
      }),
    )
    .optional(),
});

/** Validated gallery returned from Moments. */
export type GalleryRecord = z.infer<typeof gallerySchema>;

/** Returns the city names published for a gallery's scanned media. */
export const galleryLocationNames = (gallery: GalleryRecord): string[] =>
  gallery.tags?.filter((tag) => tag.category === "LOCATION").map((tag) => tag.value) ?? [];

/** Supported durable gallery scan jobs. */
export const galleryScanKindSchema = z.enum(["MEDIA", "CAPTION", "VECTOR", "TRANSLATION"]);

/** Saved source and target text for a gallery field. */
export const galleryTranslationsSchema = z.object({
  name: z.string(),
  description: z.string(),
  nameLanguage: z.enum(["", "en", "uk", "da"]),
  descriptionLanguage: z.enum(["", "en", "uk", "da"]),
  translations: z.array(
    z.object({
      field: z.enum(["name", "description"]),
      language: z.enum(["en", "uk", "da"]),
      value: z.string(),
      origin: z.enum(["MODEL", "MANUAL"]),
      needsReview: z.boolean(),
    }),
  ),
});
export type GalleryTranslations = z.infer<typeof galleryTranslationsSchema>;

/** Saved translations for one owner-authored gallery tag. */
export const tagTranslationsSchema = z.object({
  value: z.string(),
  sourceLanguage: z.enum(["", "en", "uk", "da"]),
  translations: z.array(
    z.object({
      field: z.literal("value"),
      language: z.enum(["en", "uk", "da"]),
      value: z.string(),
      origin: z.enum(["MODEL", "MANUAL"]),
      needsReview: z.boolean(),
    }),
  ),
});
export type TagTranslations = z.infer<typeof tagTranslationsSchema>;

/** Durable owner-visible scan progress returned by Moments. */
export const galleryScanSchema = z.object({
  id: z.uuid(),
  galleryId: z.uuid(),
  kind: galleryScanKindSchema.default("MEDIA"),
  triggeredBy: z.string().min(1).optional(),
  force: z.boolean().optional(),
  status: z.enum([
    "PENDING",
    "DISCOVERING",
    "RUNNING",
    "PAUSED",
    "COMPLETED",
    "PARTIAL",
    "FAILED",
    "CANCELLED",
  ]),
  totalItems: z.number().int().nonnegative().nullable(),
  processedItems: z.number().int().nonnegative(),
  successfulItems: z.number().int().nonnegative(),
  failedItems: z.number().int().nonnegative(),
  createdAt: z.string(),
  startedAt: z.string().nullable(),
  finishedAt: z.string().nullable(),
  errorSummary: z.string().nullable(),
  metadataStatus: z.object({
    publishedItems: z.number().int().nonnegative(),
    metadataItems: z.number().int().nonnegative(),
    taggedItems: z.number().int().nonnegative(),
  }),
});

/** Validated media scan job shown in gallery management. */
export type GalleryScan = z.infer<typeof galleryScanSchema>;

/** Owner-visible durable ordered scan batch. */
export const galleryScanBatchSchema = z.object({
  id: z.uuid(),
  galleryId: z.uuid(),
  status: z.enum(["PREPARING", "READY", "COMPLETED", "PARTIAL", "FAILED"]),
  steps: z.array(
    z.object({
      kind: galleryScanKindSchema,
      force: z.boolean(),
      status: z.string(),
      errorSummary: z.string().nullable(),
      job: galleryScanSchema.nullable(),
    }),
  ),
});
export type GalleryScanBatch = z.infer<typeof galleryScanBatchSchema>;

/** Owner's most recent media scan jobs for one gallery. */
export const galleryScansSchema = z.object({ items: z.array(galleryScanSchema) });

/** Validates the current user's active jobs together with their gallery names. */
export const activeGalleryScansSchema = z.object({
  items: z.array(z.object({ galleryName: z.string(), scan: galleryScanSchema })),
});

/** One visible gallery linking to a matching image. */
export const linkedGallerySchema = z.object({
  id: z.uuid(),
  name: z.string().min(1),
  type: z.enum(["ALBUM", "COLLECTION"]),
  ownerId: z.string().min(1),
});

/** Path-keyed image match returned with visible gallery links. */
export const matchingMediaSchema = z.object({
  galleryId: z.uuid(),
  linkedGalleries: z.array(linkedGallerySchema),
  path: hostPathSchema,
  mediaType: z.enum(["IMAGE", "LIVE_PHOTO"]),
  width: z.number().int().positive().nullable(),
  height: z.number().int().positive().nullable(),
  livePhotoPath: hostPathSchema.nullable(),
  caption: captionTextSchema.nullable(),
  tags: z.array(z.object({ category: z.string(), value: z.string() })),
});

/** One media result validated at the API boundary. */
export type MatchingMedia = z.infer<typeof matchingMediaSchema>;

/** One page of published gallery media details from the existing metadata route. */
export const galleryMediaCaptionPageSchema = z.object({
  items: z.array(
    z.object({
      path: hostPathSchema,
      caption: captionTextSchema.nullable(),
      tags: z.array(z.object({ category: z.string(), value: z.string() })).default([]),
    }),
  ),
  total: z.number().int().nonnegative(),
  limit: z.number().int().positive(),
  offset: z.number().int().nonnegative(),
});

/** Paged gallery search response. */
export const galleryListSchema = z.object({
  items: z.array(gallerySchema),
  metadata: z.object({
    page: z.number().int().positive(),
    size: z.number().int().positive(),
    total_count: z.number().int().nonnegative(),
    total_pages: z.number().int().nonnegative(),
  }),
  matchingMedia: z
    .object({
      items: z.array(matchingMediaSchema),
      total: z.number().int().nonnegative(),
      limit: z.number().int().positive(),
      offset: z.number().int().nonnegative(),
    })
    .optional(),
  semanticIncomplete: z.boolean().optional(),
  semanticIncompleteByCategory: z.object({ gallery: z.boolean(), photo: z.boolean() }).optional(),
});

/** Media types accepted by the paged gallery search API. */
export const galleryMediaTypeSchema = z.enum(["IMAGE", "VIDEO", "AUDIO", "OTHER", "LIVE_PHOTO"]);

/** Selected media types sent as repeated query values. */
export const galleryMediaTypeSelectionSchema = z
  .array(galleryMediaTypeSchema)
  .max(5)
  .refine((values) => new Set(values).size === values.length);

/** Media type value recognized by the gallery search API. */
export type GalleryMediaType = z.infer<typeof galleryMediaTypeSchema>;

/** Supported search and filter fields for the paged gallery API. */
export const gallerySearchSchema = z.object({
  q: z.string().trim().max(160).optional(),
  type: z.enum(["ALBUM", "COLLECTION"]).optional(),
  visibility: z.enum(["PRIVATE", "PUBLIC"]).optional(),
  mediaType: galleryMediaTypeSelectionSchema.optional(),
  location: z.string().trim().max(160).optional(),
});

/** One page of location names available to the signed-in gallery viewer. */
export const locationSuggestionsSchema = z.object({
  items: z.array(z.string().min(1).max(160)),
  hasMore: z.boolean(),
});

/** One explicit collection member returned by Moments. */
export const collectionReferenceSchema = z.object({
  id: z.uuid(),
  type: z.enum(["FILE", "DIRECTORY"]),
  path: hostPathSchema,
  createdAt: z.string(),
});

/** Collection membership list response. */
export const collectionReferencesSchema = z.object({ items: z.array(collectionReferenceSchema) });

/** Validates gallery creation before sending it to Moments. */
export const createGallerySchema = z.discriminatedUnion("type", [
  z.object({
    type: z.literal("ALBUM"),
    name: z.string().trim().min(1).max(160),
    description: z.string().max(4000).default(""),
    visibility: z.enum(["PRIVATE", "PUBLIC"]).default("PUBLIC"),
    uploadDirectory: hostPathSchema,
    wallRenderStrategy: galleryLayoutModeSchema.optional(),
  }),
  z.object({
    type: z.literal("COLLECTION"),
    name: z.string().trim().min(1).max(160),
    description: z.string().max(4000).default(""),
    visibility: z.enum(["PRIVATE", "PUBLIC"]).default("PUBLIC"),
    wallRenderStrategy: galleryLayoutModeSchema.optional(),
  }),
]);

/** Fields accepted by the owner-only gallery metadata update route. */
export const updateGallerySchema = z.object({
  name: z.string().trim().min(1).max(160),
  description: z.string().max(4000),
  visibility: z.enum(["PRIVATE", "PUBLIC"]),
  wallRenderStrategy: galleryLayoutModeSchema.optional(),
});

/** Editable user tags returned separately from scan-derived tags. */
export const userTagsSchema = z.object({
  items: z.array(z.object({ id: z.uuid(), value: z.string() })),
});

/** One new user tag accepted by the gallery tag route. */
export const userTagInputSchema = z.object({ value: z.string().trim().min(1).max(160) });

/** One login name to resolve to a stable user ID before sharing. */
export const shareUsernameSchema = z.object({
  username: z
    .string()
    .trim()
    .min(1)
    .max(128)
    .regex(/^[A-Za-z0-9_][A-Za-z0-9._-]*$/),
});

/** Saved account login and optional user-maintained display names. */
export const friendSchema = z.object({
  username: shareUsernameSchema.shape.username,
  firstName: z.string().max(80),
  lastName: z.string().max(80),
  nickname: z.string().max(80),
  createdAt: z.string(),
  updatedAt: z.string(),
});

/** Friend list payload returned for the signed-in account. */
export const friendsSchema = z.object({ items: z.array(friendSchema) });

/** Search and pagination metadata returned with one friends page. */
export const friendPageSchema = z.object({
  items: z.array(friendSchema),
  metadata: z.object({
    page: z.number().int().positive(),
    size: z.number().int().positive(),
    total_count: z.number().int().nonnegative(),
    total_pages: z.number().int().nonnegative(),
  }),
});

/** Bounded query values for the server-side friends list. */
export const friendPageQuerySchema = z.object({
  page: z.number().int().positive().max(100000),
  size: z.number().int().positive().max(500),
  q: z.string().trim().max(160),
});

/** User-supplied display details saved alongside a login. */
export const friendInputSchema = z.object({
  username: shareUsernameSchema.shape.username,
  firstName: z.string().max(80),
  lastName: z.string().max(80),
  nickname: z.string().max(80),
});

/** Number of wall tiles mounted per timed batch. */
export const imageConcurrencySchema = z.number().int().min(1).max(20);

/** Bounds carousel preview retention separately from the wall window. */
export const carouselMaxPreviewsSchema = z.number().int().min(4).max(200);
export const defaultCarouselMaxPreviews = 60;

/** Bounds the number of following previews added each interval. */
export const carouselPreloadCountSchema = z.number().int().min(1).max(20);
export const defaultCarouselPreloadCount = 3;

/** Bounds the gallery batch interval and viewer image UI publication interval. */
export const imageUiCooldownSchema = z.number().int().min(0).max(5000);
export const defaultImageUiCooldownMs = 500;

/** Bounds the delay between user-submitted gallery searches. */
export const searchSubmitCooldownSchema = z.number().int().min(0).max(60000);
export const defaultSearchSubmitCooldownMs = 0;

/** User-configurable Moments behavior flags; these are preferences only for now. */
export const momentsFeatureFlagsSchema = z.object({
  disableE5Vectors: z.boolean().default(false),
  disableImmediateSearch: z.boolean().default(false),
  searchSubmitCooldownMs: searchSubmitCooldownSchema.default(defaultSearchSubmitCooldownMs),
});

/** App-specific user settings grouped for the Moments profile JSON file. */
export const momentsSettingsSchema = z.object({
  gallery: z.object({
    maxConcurrentImageLoads: imageConcurrencySchema,
    imageUiCooldownMs: imageUiCooldownSchema.default(defaultImageUiCooldownMs),
    carouselMaxPreviews: carouselMaxPreviewsSchema.default(defaultCarouselMaxPreviews),
    carouselPreloadCount: carouselPreloadCountSchema.default(defaultCarouselPreloadCount),
  }),
  featureFlags: momentsFeatureFlagsSchema.default({
    disableE5Vectors: false,
    disableImmediateSearch: false,
    searchSubmitCooldownMs: defaultSearchSubmitCooldownMs,
  }),
});

/** Persisted Moments settings after runtime validation. */
export type MomentsSettings = z.infer<typeof momentsSettingsSchema>;

export const modelModeSchema = z.enum(["disabled", "local"]);
export const applicationSettingSchema = z.union([
  z.object({
    name: z.enum(["ai.captions", "ai.vectors", "ai.translate", "media.processor"]),
    value: modelModeSchema,
    description: z.string(),
  }),
  z.object({
    name: z.enum(["ai.offload", "ai.singleBackgroundModel"]),
    value: z.enum(["true", "false"]),
    description: z.string(),
  }),
]);
/** Validate values against their owning setting before making an API request. */
export const applicationSettingUpdateSchema = z.union([
  applicationSettingSchema.options[0].omit({ description: true }),
  applicationSettingSchema.options[1].omit({ description: true }),
]);
export type ApplicationSetting = z.infer<typeof applicationSettingSchema>;
