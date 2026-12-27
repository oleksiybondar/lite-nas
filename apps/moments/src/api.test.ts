import { afterEach, expect, test, vi } from "vitest";
import {
  cleanupAIMetadata,
  loadAIModels,
  loadGallerySettings,
  loadMe,
  loadMomentsConfig,
  login,
  logout,
  momentsApiPath,
  reloadAIModel,
  request,
  restartAIModel,
  saveGallerySettings,
  saveSharedMode,
  startAIModels,
  unloadAIModel,
  updateApplicationSetting,
} from "./api";
import { applicationSettingUpdateSchema } from "./schemas";

afterEach(() => vi.unstubAllGlobals());

test.each(["true", "false"])("IR-004: offload API submits string policy %s", async (value) => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(
      new Response(JSON.stringify({ name: "ai.offload", value, description: "" }), { status: 200 }),
    );
  vi.stubGlobal("fetch", fetchMock);
  await updateApplicationSetting("ai.offload", value);
  expect(fetchMock).toHaveBeenCalledWith(
    "/api/settings/ai.offload",
    expect.objectContaining({ method: "PUT", body: JSON.stringify({ value }) }),
  );
});

test.each([
  ["ai.offload", "local"],
  ["ai.offload", "disabled"],
  ["ai.singleBackgroundModel", "local"],
  ["ai.singleBackgroundModel", "disabled"],
  ["ai.captions", "true"],
  ["ai.translate", "false"],
])("IR-004: rejects value %s/%s at the settings boundary", (name, value) => {
  expect(applicationSettingUpdateSchema.safeParse({ name, value }).success).toBe(false);
});

test.each(["true", "false"])("IR-005: single background model API accepts %s", async (value) => {
  const setting = { name: "ai.singleBackgroundModel", value, description: "" };
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify(setting))));
  await expect(updateApplicationSetting(setting.name, value)).resolves.toEqual(setting);
});

test.each(["caption", "embedding", "translate"] as const)(
  "IR-005: unload routes the %s model",
  async (id) => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"unloaded":true}'));
    vi.stubGlobal("fetch", fetchMock);
    await unloadAIModel(id);
    expect(fetchMock).toHaveBeenCalledWith(
      `/api/ai-models/${id}/unload`,
      expect.objectContaining({ method: "POST", body: "{}" }),
    );
  },
);

test("IR-005: unload rejects a false acknowledgement", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response('{"unloaded":false}')));
  await expect(unloadAIModel("caption")).rejects.toThrow();
});

test("IR-004: invalid offload policy is rejected before fetching", async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
  await updateApplicationSetting("ai.offload", "local").catch(() => undefined);
  expect(fetchMock).not.toHaveBeenCalled();
});

test("embedded Moments uses its dedicated API mount", () => {
  vi.stubGlobal("window", { location: { pathname: "/apps/moments/" } });
  expect(momentsApiPath("/api/galleries")).toBe("/apps/moments/api/galleries");
});

test("AI model status accepts empty upstream upgrade status as idle", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          $schema: "https://moments.localhost/schemas/AiModelsOutputBody.json",
          models: [
            {
              id: "caption",
              name: "SmolVLM image captions",
              status: "running",
              version: "dd2023642d900606c2e56725a1d422485e2a0392",
              processes: 1,
              configured: true,
              reloadSupported: true,
              upgradeSupported: false,
              upgradeStatus: "",
            },
            {
              id: "embedding",
              name: "Text embeddings",
              status: "running",
              version: "ccc66d3bcd826f577e26b9a4072cc5fe3a7ad6a3",
              variant: "e5",
              processes: 1,
              configured: true,
              reloadSupported: true,
              upgradeSupported: true,
              upgradeStatus: "",
            },
          ],
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    ),
  );
  await expect(loadAIModels()).resolves.toMatchObject([
    { id: "caption", upgradeStatus: "idle" },
    { id: "embedding", upgradeStatus: "idle" },
  ]);
});

test("caption reload uses the current model API identifier", async () => {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        model: {
          id: "caption",
          name: "SmolVLM image captions",
          status: "running",
          processes: 1,
          configured: true,
          reloadSupported: true,
          upgradeSupported: false,
          upgradeStatus: "",
        },
      }),
      { status: 200 },
    ),
  );
  vi.stubGlobal("fetch", fetchMock);
  await reloadAIModel("caption");
  expect(fetchMock.mock.calls[0][0]).toBe("/api/ai-models/caption/reload");
});

test("AI model start action returns enabled services without saving settings", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify({ started: ["ai.captions"] }), { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  await expect(startAIModels()).resolves.toEqual(["ai.captions"]);
  expect(fetchMock).toHaveBeenCalledWith(
    "/api/settings/ai/start",
    expect.objectContaining({ method: "POST", body: "{}" }),
  );
});

test("AI metadata cleanup uses the authenticated route and validates its count", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify({ deleted: 17 }), { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  await expect(cleanupAIMetadata()).resolves.toBe(17);
  expect(fetchMock).toHaveBeenCalledWith(
    "/api/ai-metadata/cleanup",
    expect.objectContaining({ method: "POST", body: "{}" }),
  );
});

test.each(["caption", "embedding", "translate"] as const)(
  "AI service restart sends the validated %s model identifier",
  async (id) => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(new Response(JSON.stringify({ restarted: true }), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    await expect(restartAIModel(id)).resolves.toBeUndefined();
    expect(fetchMock).toHaveBeenCalledWith(
      `/api/ai-models/${id}/restart`,
      expect.objectContaining({ method: "POST", body: "{}" }),
    );
  },
);

test("Moments picker configuration accepts a clean absolute working directory", async () => {
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValue(
        new Response(JSON.stringify({ workingDir: "/NASPool/Photos" }), { status: 200 }),
      ),
  );
  await expect(loadMomentsConfig()).resolves.toBe("/NASPool/Photos");
});

test("Moments picker configuration rejects a relative working directory", async () => {
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValue(new Response(JSON.stringify({ workingDir: "Photos" }), { status: 200 })),
  );
  await expect(loadMomentsConfig()).rejects.toThrow();
});

// Requirements: moments/FR-001
test("current user response is validated before use", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          data: {
            authenticated: true,
            auth_type: "jwt",
            user: { id: "1", login: "alice" },
            roles: [],
            scopes: [],
          },
        }),
        { status: 200 },
      ),
    ),
  );
  await expect(loadMe()).resolves.toMatchObject({ user: { login: "alice" } });
});

// Requirements: moments/FR-001
test("malformed current user response is rejected", async () => {
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValue(
        new Response(JSON.stringify({ data: { authenticated: true } }), { status: 200 }),
      ),
  );
  await expect(loadMe()).rejects.toThrow();
});

// Requirements: moments/FR-004
test("profile request retries once after refreshing an expired access cookie", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce(new Response(null, { status: 401 }))
    .mockResolvedValueOnce(
      new Response(JSON.stringify({ data: { authenticated: true, user: { id: "1" } } }), {
        status: 200,
      }),
    )
    .mockResolvedValueOnce(new Response("{}", { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  await expect(request("/f/profile/ui")).resolves.toHaveProperty("status", 200);
});

test("simultaneous expired requests share one cookie refresh", async () => {
  let completeRefresh: (response: Response) => void = () => undefined;
  const refresh = new Promise<Response>((resolve) => {
    completeRefresh = resolve;
  });
  const fetchMock = vi.fn((path: string) => {
    if (path.endsWith("/auth/refresh")) return refresh;
    return Promise.resolve(
      new Response(null, { status: fetchMock.mock.calls.length <= 2 ? 401 : 200 }),
    );
  });
  vi.stubGlobal("fetch", fetchMock);
  const requests = Promise.all([request("/f/one"), request("/f/two")]);
  await vi.waitFor(() => expect(fetchMock.mock.calls.length).toBe(3));
  completeRefresh(
    new Response(JSON.stringify({ data: { authenticated: true, user: { id: "1" } } }), {
      status: 200,
    }),
  );
  await requests;
  expect(fetchMock.mock.calls.filter(([path]) => path === "/api/auth/refresh")).toHaveLength(1);
});

// Requirements: moments/FR-001. Login sends a validated credential pair.
test("login accepts a valid authenticated session response", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ data: { authenticated: true, user: { id: "alice" } } }), {
        status: 200,
      }),
    ),
  );
  await expect(login({ login: "alice", password: "secret" })).resolves.toBe("/");
});

test("login sends the requested return path", async () => {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        data: { authenticated: true, user: { id: "alice" }, redirect_to: "/galleries/saved" },
      }),
    ),
  );
  vi.stubGlobal("fetch", fetchMock);
  await login({ login: "alice", password: "secret" }, "/galleries/saved");
  expect(fetchMock.mock.calls[0][0]).toBe("/api/auth/login?redirect_to=%2Fgalleries%2Fsaved");
});

test("login uses the validated return path echoed by the backend", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          data: { authenticated: true, user: { id: "alice" }, redirect_to: "/galleries/saved" },
        }),
      ),
    ),
  );
  await expect(login({ login: "alice", password: "secret" }, "/galleries/saved")).resolves.toBe(
    "/galleries/saved",
  );
});

// Requirements: moments/FR-001. Invalid credentials never reach the transport.
test("login rejects malformed credentials before requesting auth", async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
  await expect(login({ login: "bad name", password: "x" })).rejects.toThrow();
});

// Requirements: moments/FR-001. Logout propagates successful revocation.
test("logout accepts a successful revocation response", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 200 })));
  await expect(logout()).resolves.toBeUndefined();
});

// Requirements: moments/FR-002. Shared appearance changes use the profile route.
test("shared appearance writes a validated profile document", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 200 })));
  await expect(saveSharedMode("light")).resolves.toBeUndefined();
});

test("Moments gallery settings load from the authenticated profile file", async () => {
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValue(
        new Response(JSON.stringify({ gallery: { maxConcurrentImageLoads: 12 } }), { status: 200 }),
      ),
  );
  await expect(loadGallerySettings()).resolves.toMatchObject({
    maxConcurrentImageLoads: 12,
    imageUiCooldownMs: 500,
    carouselMaxPreviews: 60,
    carouselPreloadCount: 3,
  });
});

test("Moments gallery settings default old profiles to a 500 millisecond interval", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ gallery: { maxConcurrentImageLoads: 12 } }), {
        status: 200,
      }),
    ),
  );
  await expect(loadGallerySettings()).resolves.toMatchObject({
    maxConcurrentImageLoads: 12,
    imageUiCooldownMs: 500,
    carouselMaxPreviews: 60,
    carouselPreloadCount: 3,
  });
});

test("Moments gallery settings load the saved image UI cooldown", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          gallery: { maxConcurrentImageLoads: 12, imageUiCooldownMs: 175 },
        }),
        { status: 200 },
      ),
    ),
  );
  await expect(loadGallerySettings()).resolves.toMatchObject({
    maxConcurrentImageLoads: 12,
    imageUiCooldownMs: 175,
    carouselMaxPreviews: 60,
    carouselPreloadCount: 3,
  });
});

test("Moments gallery settings default to ten when the profile file is absent", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 404 })));
  await expect(loadGallerySettings()).resolves.toMatchObject({
    maxConcurrentImageLoads: 10,
    imageUiCooldownMs: 500,
    carouselMaxPreviews: 60,
    carouselPreloadCount: 3,
  });
});

test("Moments gallery settings use a validated browser value when the profile file is absent", async () => {
  vi.stubGlobal("window", {
    localStorage: { getItem: (key: string) => (key === "moments-image-concurrency" ? "12" : null) },
  });
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 404 })));
  await expect(loadGallerySettings()).resolves.toMatchObject({
    maxConcurrentImageLoads: 12,
    imageUiCooldownMs: 500,
    carouselMaxPreviews: 60,
    carouselPreloadCount: 3,
  });
});

test("Moments loads independently saved carousel preview settings", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          gallery: {
            maxConcurrentImageLoads: 12,
            imageUiCooldownMs: 500,
            carouselMaxPreviews: 48,
            carouselPreloadCount: 5,
          },
        }),
        { status: 200 },
      ),
    ),
  );
  await expect(loadGallerySettings()).resolves.toMatchObject({
    carouselMaxPreviews: 48,
    carouselPreloadCount: 5,
  });
});

test("Moments restores validated carousel settings from browser storage when the profile is absent", async () => {
  vi.stubGlobal("window", {
    localStorage: {
      getItem: (key: string) =>
        ({
          "moments-carousel-max-previews": "48",
          "moments-carousel-preload-count": "5",
        })[key as "moments-carousel-max-previews" | "moments-carousel-preload-count"] ?? null,
    },
  });
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 404 })));
  await expect(loadGallerySettings()).resolves.toMatchObject({
    carouselMaxPreviews: 48,
    carouselPreloadCount: 5,
  });
});

test("Moments gallery settings write a grouped document through File Service", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 201 }));
  vi.stubGlobal("fetch", fetchMock);
  await saveGallerySettings({
    maxConcurrentImageLoads: 12,
    imageUiCooldownMs: 100,
    carouselMaxPreviews: 60,
    carouselPreloadCount: 3,
  });
  expect(fetchMock).toHaveBeenCalledWith(
    "/f/profile/moments",
    expect.objectContaining({
      method: "PUT",
      body: expect.stringContaining(
        '"gallery":{"maxConcurrentImageLoads":12,"imageUiCooldownMs":100,"carouselMaxPreviews":60,"carouselPreloadCount":3}',
      ),
    }),
  );
});

test("Moments gallery settings save the selected image UI cooldown", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 201 }));
  vi.stubGlobal("fetch", fetchMock);
  await saveGallerySettings({
    maxConcurrentImageLoads: 12,
    imageUiCooldownMs: 1500,
    carouselMaxPreviews: 60,
    carouselPreloadCount: 3,
  });
  expect(fetchMock).toHaveBeenCalledWith(
    "/f/profile/moments",
    expect.objectContaining({
      method: "PUT",
      body: expect.stringContaining(
        '"gallery":{"maxConcurrentImageLoads":12,"imageUiCooldownMs":1500,"carouselMaxPreviews":60,"carouselPreloadCount":3}',
      ),
    }),
  );
});

test("Moments saves both carousel settings in the profile document", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 201 }));
  vi.stubGlobal("fetch", fetchMock);
  await saveGallerySettings({
    maxConcurrentImageLoads: 12,
    imageUiCooldownMs: 500,
    carouselMaxPreviews: 48,
    carouselPreloadCount: 5,
  });
  expect(fetchMock).toHaveBeenCalledWith(
    "/f/profile/moments",
    expect.objectContaining({
      body: expect.stringContaining('"carouselMaxPreviews":48,"carouselPreloadCount":5'),
    }),
  );
});

test("Moments still saves the profile when browser storage is unavailable", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 201 }));
  vi.stubGlobal("window", {
    localStorage: {
      getItem: () => null,
      setItem: () => {
        throw Error("denied");
      },
    },
  });
  vi.stubGlobal("fetch", fetchMock);
  await saveGallerySettings({
    maxConcurrentImageLoads: 10,
    imageUiCooldownMs: 500,
    carouselMaxPreviews: 60,
    carouselPreloadCount: 3,
  });
  expect(fetchMock).toHaveBeenCalledTimes(1);
});

test("Moments gallery settings reject invalid concurrency before writing", async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
  await expect(
    saveGallerySettings({
      maxConcurrentImageLoads: 21,
      imageUiCooldownMs: 100,
      carouselMaxPreviews: 60,
      carouselPreloadCount: 3,
    }),
  ).rejects.toThrow();
});

test("Moments gallery settings reject cooldowns outside the supported range", async () => {
  await expect(
    saveGallerySettings({
      maxConcurrentImageLoads: 12,
      imageUiCooldownMs: 5001,
      carouselMaxPreviews: 60,
      carouselPreloadCount: 3,
    }),
  ).rejects.toThrow();
});

test("Moments rejects a carousel preview cap outside the supported range", async () => {
  await expect(
    saveGallerySettings({
      maxConcurrentImageLoads: 10,
      imageUiCooldownMs: 500,
      carouselMaxPreviews: 201,
      carouselPreloadCount: 3,
    }),
  ).rejects.toThrow();
});

test("Moments rejects a carousel preload count outside the supported range", async () => {
  await expect(
    saveGallerySettings({
      maxConcurrentImageLoads: 10,
      imageUiCooldownMs: 500,
      carouselMaxPreviews: 60,
      carouselPreloadCount: 21,
    }),
  ).rejects.toThrow();
});

// Requirements: moments/FR-001. Auth failures cannot trigger recursive refresh.
test("auth route rejection returns without another refresh attempt", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 401 }));
  vi.stubGlobal("fetch", fetchMock);
  await request("/api/auth/login");
  expect(fetchMock).toHaveBeenCalledTimes(1);
});

// Requirements: moments/FR-001. Failed rotation leaves a protected request unauthorized.
test("protected request stays unauthorized when refresh fails", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 401 })));
  await expect(request("/f/profile/ui")).resolves.toHaveProperty("status", 401);
});

// Requirements: moments/FR-001. An expired browser session resolves to no current user.
test("current user is absent after refresh also expires", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 401 })));
  await expect(loadMe()).resolves.toBeNull();
});

// Requirements: moments/FR-001. A rotated session restores the current user.
test("current user loads after refreshing an expired access cookie", async () => {
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValueOnce(new Response(null, { status: 401 }))
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ data: { authenticated: true, user: { id: "alice" } } }), {
          status: 200,
        }),
      )
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            data: {
              authenticated: true,
              auth_type: "jwt",
              user: { id: "alice", login: "alice" },
              roles: [],
              scopes: [],
            },
          }),
          { status: 200 },
        ),
      ),
  );
  await expect(loadMe()).resolves.toMatchObject({ user: { login: "alice" } });
});

// Requirements: moments/FR-001. Revocation errors remain visible to the caller.
test("logout rejects a failed revocation response", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 503 })));
  await expect(logout()).rejects.toThrow("Sign out failed.");
});

// Requirements: moments/FR-001. An unavailable current-user endpoint is an error.
test("current user rejects a service failure", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 503 })));
  await expect(loadMe()).rejects.toThrow("Could not load your session.");
});

// Requirements: moments/FR-001. Rejected login responses do not create a session.
test("login rejects failed credential verification", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 401 })));
  await expect(login({ login: "alice", password: "secret" })).rejects.toThrow("Sign in failed.");
});
