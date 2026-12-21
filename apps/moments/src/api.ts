import {
  type AuthFlow,
  authFlowSchema,
  type PasswordConversation,
  passwordReplySchema,
} from "@lite-nas/authentication";
import { getLabel, loadLocalLanguage } from "@lite-nas/language";
import {
  authDestination,
  readProfileDocument,
  saveLocalSharedUi,
  sharedUiSchema,
  writeProfileDocument,
} from "@lite-nas/profile";
import type { ThemeMode } from "@lite-nas/theme";
import { z } from "zod";
import {
  type AIModelStatus,
  type ApplicationSetting,
  aiModelStatusSchema,
  aiModelsSchema,
  applicationSettingSchema,
  applicationSettingUpdateSchema,
  carouselMaxPreviewsSchema,
  carouselPreloadCountSchema,
  defaultCarouselMaxPreviews,
  defaultCarouselPreloadCount,
  defaultImageUiCooldownMs,
  imageConcurrencySchema,
  loginSchema,
  type Me,
  meSchema,
  momentsConfigSchema,
  momentsFeatureFlagsSchema,
  momentsQueueSchema,
  momentsSettingsSchema,
  sessionSchema,
} from "./schemas";

/** Event raised when a browser session cannot authorize protected requests. */
export const sessionExpiredEvent = "lite-nas-moments-session-expired";

/** Resolves API failures with the language selected in the current browser. */
const localLabel = (key: string): string => getLabel(loadLocalLanguage(), key);

/** Routes embedded Moments API calls around the admin host's gateway API. */
export const momentsApiPath = (path: string): string => {
  if (!path.startsWith("/api/")) throw new Error("Expected a Moments API path.");
  return typeof window !== "undefined" && window.location.pathname.startsWith("/apps/moments/")
    ? `/apps/moments${path}`
    : path;
};

/** Notifies the mounted shell that credentials can no longer be renewed. */
const notifySessionExpired = (): void => {
  if (typeof window !== "undefined") window.dispatchEvent(new Event(sessionExpiredEvent));
};

/** Rotates cookies once and rejects unavailable or malformed renewal responses. */
let pendingRefresh: Promise<boolean> | null = null;

export const refreshSession = (): Promise<boolean> => {
  if (pendingRefresh) return pendingRefresh;
  pendingRefresh = (async () => {
    try {
      const response = await fetch(momentsApiPath("/api/auth/refresh"), {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: "{}",
      });
      if (!response.ok) return false;
      sessionSchema.parse(await response.json());
      return true;
    } catch {
      return false;
    } finally {
      pendingRefresh = null;
    }
  })();
  return pendingRefresh;
};

/** Sends a same-origin browser request with the existing HttpOnly auth cookies. */
export const request = async (path: string, init?: RequestInit): Promise<Response> => {
  const response = await fetch(path, { ...init, credentials: "include" });
  if (response.status !== 401 || path.startsWith(momentsApiPath("/api/auth/"))) return response;
  if (!(await refreshSession())) {
    notifySessionExpired();
    return response;
  }
  const retried = await fetch(path, { ...init, credentials: "include" });
  if (retried.status === 401) notifySessionExpired();
  return retried;
};

export const loadApplicationSettings = async (
  signal?: AbortSignal,
): Promise<ApplicationSetting[]> => {
  const response = await request(momentsApiPath("/api/settings"), { signal });
  if (!response.ok) throw new Error(String(response.status));
  return z.array(applicationSettingSchema).parse(await response.json());
};

/** Global E5 similarity threshold and whether an administrator saved it. */
export const searchCalibrationSchema = z.object({
  model: z.literal("e5"),
  threshold: z.number().min(-1).max(1),
  calibrated: z.boolean(),
});

/** Reads the current administrator-managed semantic-search calibration. */
export const loadSearchCalibration = async (signal?: AbortSignal) => {
  const response = await request(momentsApiPath("/api/search-calibration"), { signal });
  if (!response.ok) throw new Error(String(response.status));
  return searchCalibrationSchema.parse(await response.json());
};

/** Saves the global E5 similarity cutoff after validating it locally. */
export const saveSearchCalibration = async (threshold: number) => {
  const value = z.number().min(-1).max(1).parse(threshold);
  const response = await request(momentsApiPath("/api/search-calibration"), {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ threshold: value }),
  });
  if (!response.ok) throw new Error(String(response.status));
  return searchCalibrationSchema.parse(await response.json());
};

export const updateApplicationSetting = async (
  name: string,
  value: string,
): Promise<ApplicationSetting> => {
  const setting = applicationSettingUpdateSchema.parse({ name, value });
  const response = await request(momentsApiPath(`/api/settings/${setting.name}`), {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ value: setting.value }),
  });
  if (!response.ok) throw new Error(String(response.status));
  return applicationSettingSchema.parse(await response.json());
};

/** Loads administrator-visible runtime state for the local model workers. */
export const loadAIModels = async () => {
  const response = await request(momentsApiPath("/api/ai-models"));
  if (!response.ok) throw new Error(`AI model status request failed (${response.status}).`);
  return aiModelsSchema.parse(await response.json()).models;
};

/** Starts currently enabled AI services without changing their saved settings. */
export const startAIModels = async (): Promise<string[]> => {
  const response = await request(momentsApiPath("/api/settings/ai/start"), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  if (!response.ok) throw new Error(`AI model start failed (${response.status}).`);
  return z
    .object({
      started: z.array(z.enum(["ai.captions", "ai.vectors", "ai.translate"])),
    })
    .parse(await response.json()).started;
};

/** Removes current model-generated metadata through the administrator cleanup RPC. */
export const cleanupAIMetadata = async (): Promise<number> => {
  const response = await request(momentsApiPath("/api/ai-metadata/cleanup"), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  if (!response.ok) throw new Error(`AI metadata cleanup failed (${response.status}).`);
  return z.object({ deleted: z.number().int().nonnegative() }).parse(await response.json()).deleted;
};

/** Requests a reload for one validated model worker identifier. */
export const reloadAIModel = async (modelId: "caption" | "embedding") => {
  const response = await request(momentsApiPath(`/api/ai-models/${modelId}/reload`), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  if (!response.ok) throw new Error(`AI model reload failed (${response.status}).`);
  return aiModelStatusSchema.parse((await response.json()).model);
};

/** Manually starts or restarts one enabled AI worker service. */
export const restartAIModel = async (modelId: AIModelStatus["id"]): Promise<void> => {
  const id = aiModelStatusSchema.shape.id.parse(modelId);
  const response = await request(momentsApiPath(`/api/ai-models/${id}/restart`), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  if (!response.ok) throw new Error(`AI service restart failed (${response.status}).`);
  z.object({ restarted: z.literal(true) }).parse(await response.json());
};

/** Releases cached model resources without stopping the worker or changing its policies. */
export const unloadAIModel = async (modelId: AIModelStatus["id"]): Promise<void> => {
  const id = aiModelStatusSchema.shape.id.parse(modelId);
  const response = await request(momentsApiPath(`/api/ai-models/${id}/unload`), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  if (!response.ok) throw new Error(`AI model offload failed (${response.status}).`);
  z.object({ unloaded: z.literal(true) }).parse(await response.json());
};

/** Requests the configured ONNX embedding service to upgrade from its public upstream revision. */
export const upgradeAIModel = async (modelId: "embedding") => {
  const response = await request(momentsApiPath(`/api/ai-models/${modelId}/upgrade`), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  if (!response.ok) throw new Error(`AI model upgrade failed (${response.status}).`);
  return aiModelStatusSchema.parse((await response.json()).model);
};

/** Reads the Moments queue entries visible to the signed-in user. */
export const loadMomentsQueue = async () => {
  const response = await request(momentsApiPath("/api/moments/queue"));
  if (!response.ok) throw new Error(`Moments queue request failed (${response.status}).`);
  const envelope = await response.json();
  return momentsQueueSchema.parse(envelope.data);
};

/** Removes queued work while allowing the currently running task to finish. */
export const clearMomentsQueue = async () => {
  const response = await request(momentsApiPath("/api/moments/queue"), { method: "DELETE" });
  if (!response.ok) throw new Error(`Moments queue clear failed (${response.status}).`);
  return z
    .object({ data: z.object({ cleared: z.number().int().nonnegative() }) })
    .parse(await response.json()).data.cleared;
};

/** Loads the verified current user, rotating an expired session once. */
export const loadMe = async (): Promise<Me | null> => {
  let response = await request(momentsApiPath("/api/auth/me"));
  if (response.status === 401) {
    if (!(await refreshSession())) {
      notifySessionExpired();
      return null;
    }
    response = await request(momentsApiPath("/api/auth/me"));
  }
  if (response.status === 401) {
    notifySessionExpired();
    return null;
  }
  if (!response.ok) throw new Error(localLabel("moments.api.sessionFailed"));
  const body: unknown = await response.json();
  return meSchema.parse(body).data;
};

/** Authenticates a validated credential pair through Moments. */
export const login = async (
  credentials: { login: string; password: string },
  redirectTo = "/",
): Promise<string> => {
  const result = await beginLogin(credentials, redirectTo);
  if (!result.authenticated) throw new Error(localLabel("common.passwordChangeFailed"));
  return authDestination(result.redirect_to ?? redirectTo);
};

/** Begins login and preserves a PAM password-change prompt when required. */
export const beginLogin = async (
  credentials: { login: string; password: string },
  redirectTo = "/",
): Promise<AuthFlow> => {
  const payload = loginSchema.parse(credentials);
  const destination = authDestination(redirectTo);
  const path = `${momentsApiPath("/api/auth/login")}?${new URLSearchParams({ redirect_to: destination })}`;
  const response = await request(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!response.ok) throw new Error(localLabel("common.signInFailed"));
  return authFlowSchema.parse(await response.json()).data;
};

/** Auth settings endpoint under the active Moments API prefix. */
export const momentsMFAEndpoint = momentsApiPath("/api/auth/mfa");

/** Starts a password change for the current signed-in user. */
export const startPasswordChange = async (): Promise<AuthFlow> => {
  const path = momentsApiPath("/api/auth/password/start");
  const input: RequestInit = {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  };
  let response = await request(path, input);
  if (response.status === 401 && (await refreshSession())) response = await request(path, input);
  if (!response.ok) throw new Error(localLabel("common.passwordChangeFailed"));
  return authFlowSchema.parse(await response.json()).data;
};

/** Answers one pending PAM prompt through Moments. */
export const replyPasswordChange = async (
  conversation: PasswordConversation,
  answer: string,
): Promise<AuthFlow> => {
  const payload = passwordReplySchema.parse({
    conversation_id: conversation.id,
    sequence: conversation.sequence,
    answer,
  });
  const response = await request(momentsApiPath("/api/auth/password/reply"), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!response.ok) throw new Error(localLabel("common.passwordChangeFailed"));
  return authFlowSchema.parse(await response.json()).data;
};

/** Revokes the current browser refresh session. */
export const logout = async (): Promise<void> => {
  const response = await request(momentsApiPath("/api/auth/logout"), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  if (!response.ok) throw new Error(localLabel("moments.settings.logoutFailed"));
};

/** Returns the server configured initial path for Moments file pickers. */
export const loadMomentsConfig = async (): Promise<string> => {
  const response = await request(momentsApiPath("/api/config"));
  if (!response.ok) throw new Error(localLabel("moments.settings.configFailed"));
  const body: unknown = await response.json();
  return momentsConfigSchema.parse(body).workingDir;
};

/** Saves a validated shared appearance preference through File Service. */
export const saveSharedMode = async (value: ThemeMode): Promise<void> => {
  const preference = sharedUiSchema.parse({
    preferredMode: value,
    preferredLanguage: loadLocalLanguage(),
  });
  saveLocalSharedUi(preference);
  await writeProfileDocument(
    (path, body) =>
      request(path, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      }),
    "ui",
    sharedUiSchema,
    preference,
  );
};

/** Shape shared by profile and browser gallery preference loading. */
type GallerySettings = {
  maxConcurrentImageLoads: number;
  imageUiCooldownMs: number;
  carouselMaxPreviews: number;
  carouselPreloadCount: number;
  featureFlags: ReturnType<typeof momentsFeatureFlagsSchema.parse>;
};

/** Reads saved Moments preferences from the authenticated profile document. */
const loadProfileGallerySettings = async (): Promise<GallerySettings | null> => {
  try {
    const settings = await readProfileDocument(request, "moments", momentsSettingsSchema);
    if (!settings) return null;
    return {
      maxConcurrentImageLoads: settings.gallery.maxConcurrentImageLoads,
      imageUiCooldownMs: settings.gallery.imageUiCooldownMs,
      carouselMaxPreviews: settings.gallery.carouselMaxPreviews,
      carouselPreloadCount: settings.gallery.carouselPreloadCount,
      featureFlags: settings.featureFlags,
    };
  } catch {
    return null;
  }
};

/** Returns a validated browser preference or its default when storage is unavailable. */
const readLocalNumber = (key: string, schema: z.ZodType<number>, fallback: number): number => {
  try {
    const parsed = schema.safeParse(Number(window.localStorage.getItem(key)));
    return parsed.success ? parsed.data : fallback;
  } catch {
    return fallback;
  }
};

/** Reads validated gallery preferences from browser storage when the profile is empty. */
const loadLocalGallerySettings = (): GallerySettings => {
  return {
    maxConcurrentImageLoads: readLocalNumber(
      "moments-image-concurrency",
      imageConcurrencySchema,
      10,
    ),
    imageUiCooldownMs: defaultImageUiCooldownMs,
    carouselMaxPreviews: readLocalNumber(
      "moments-carousel-max-previews",
      carouselMaxPreviewsSchema,
      defaultCarouselMaxPreviews,
    ),
    carouselPreloadCount: readLocalNumber(
      "moments-carousel-preload-count",
      carouselPreloadCountSchema,
      defaultCarouselPreloadCount,
    ),
    featureFlags: loadLocalFeatureFlags(),
  };
};

/** Loads validated gallery preferences from the user profile and browser fallback. */
export const loadGallerySettings = async (): Promise<GallerySettings> =>
  (await loadProfileGallerySettings()) ?? loadLocalGallerySettings();

/** Loads locally persisted feature flags, using validated defaults when unavailable. */
const loadLocalFeatureFlags = (): ReturnType<typeof momentsFeatureFlagsSchema.parse> => {
  try {
    const local = window.localStorage.getItem("moments-feature-flags");
    return local
      ? momentsFeatureFlagsSchema.parse(JSON.parse(local))
      : momentsFeatureFlagsSchema.parse({});
  } catch {
    return momentsFeatureFlagsSchema.parse({});
  }
};

let gallerySaveQueue = Promise.resolve();

/** Saves gallery preferences together so changing one value preserves the other. */
export const saveGallerySettings = async (values: {
  maxConcurrentImageLoads: number;
  imageUiCooldownMs: number;
  carouselMaxPreviews: number;
  carouselPreloadCount: number;
  featureFlags?: ReturnType<typeof momentsFeatureFlagsSchema.parse>;
}): Promise<void> => {
  const currentFeatureFlags = loadLocalFeatureFlags();
  const featureFlags = momentsFeatureFlagsSchema.parse(values.featureFlags ?? currentFeatureFlags);
  const settings = momentsSettingsSchema.parse({ gallery: values, featureFlags });
  try {
    if (typeof window !== "undefined") {
      const storage = window.localStorage;
      storage.setItem(
        "moments-image-concurrency",
        String(settings.gallery.maxConcurrentImageLoads),
      );
      storage.setItem(
        "moments-carousel-max-previews",
        String(settings.gallery.carouselMaxPreviews),
      );
      storage.setItem(
        "moments-carousel-preload-count",
        String(settings.gallery.carouselPreloadCount),
      );
      storage.setItem("moments-feature-flags", JSON.stringify(settings.featureFlags));
    }
  } catch {
    // Profile persistence remains available when browser storage is denied.
  }
  const pending = gallerySaveQueue.then(() =>
    writeProfileDocument(
      (path, body) =>
        request(path, {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        }),
      "moments",
      momentsSettingsSchema,
      settings,
    ),
  );
  gallerySaveQueue = pending.catch(() => undefined);
  return pending;
};
