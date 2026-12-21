// @vitest-environment jsdom
import { languageStorageKey } from "@lite-nas/language";
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "./App";
import {
  beginLogin,
  loadApplicationSettings,
  loadGallerySettings,
  loadMe,
  loadMomentsConfig,
  loadMomentsQueue,
  logout,
  request,
  saveGallerySettings,
  saveSharedMode,
  updateApplicationSetting,
} from "./api";
import type { Me } from "./schemas";
import { renderWithLanguage as render } from "./test-utils/language";

vi.mock("./api", () => ({
  sessionExpiredEvent: "lite-nas-moments-session-expired",
  loadMomentsConfig: vi.fn(),
  loadMomentsQueue: vi.fn(),
  loadApplicationSettings: vi.fn(),
  updateApplicationSetting: vi.fn(),
  loadGallerySettings: vi.fn(),
  loadMe: vi.fn(),
  beginLogin: vi.fn(),
  momentsMFAEndpoint: "/api/auth/mfa",
  refreshSession: vi.fn(),
  logout: vi.fn(),
  startPasswordChange: vi.fn(),
  replyPasswordChange: vi.fn(),
  request: vi.fn(),
  saveSharedMode: vi.fn(),
  saveGallerySettings: vi.fn(),
}));

const me: Me = {
  authenticated: true,
  auth_type: "password",
  user: { id: "alice", login: "alice" },
  roles: ["owner"],
  scopes: ["read"],
};

/** Gives the shell unavailable optional resources while keeping auth controlled. */
function renderMomentsApp(concurrency = 10, imageUiCooldownMs = 500): void {
  vi.mocked(loadMomentsConfig).mockResolvedValue("/home/oleksiybondar");
  vi.mocked(loadGallerySettings).mockResolvedValue({
    maxConcurrentImageLoads: concurrency,
    imageUiCooldownMs,
    carouselMaxPreviews: 60,
    carouselPreloadCount: 3,
    featureFlags: {
      disableE5Vectors: false,
      disableImmediateSearch: false,
      searchSubmitCooldownMs: 0,
    },
  });
  vi.mocked(saveGallerySettings).mockResolvedValue(undefined);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response("", { status: 404 })),
  );
  vi.mocked(request).mockResolvedValue(new Response("", { status: 404 }));
  render(<App />);
}

/** Submits the visible credential form through the browser login action. */
async function submitLogin(): Promise<void> {
  await screen.findByText("Sign in to Moments");
  fireEvent.change(screen.getByLabelText(/Login/i), { target: { value: "alice" } });
  fireEvent.change(screen.getByLabelText(/Password/i), { target: { value: "secret" } });
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  });
}

/** Chooses one authenticated navigation action through the shared user menu. */
async function chooseUserAction(testId: string): Promise<void> {
  fireEvent.click(await screen.findByRole("button", { name: "User menu" }));
  await act(async () => {
    fireEvent.click(screen.getByTestId(testId));
  });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
  window.localStorage.removeItem("moments-image-concurrency");
  window.localStorage.removeItem(languageStorageKey);
  window.history.replaceState({}, "", "/");
});

test.each([
  "/galleries/00000000-0000-4000-8000-000000000001",
  "/apps/moments/galleries/00000000-0000-4000-8000-000000000001",
])("a signed-in user opening %s stays on the gallery route", async (path) => {
  window.history.replaceState({}, "", path);
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp();
  expect(await screen.findByText("Could not open this gallery.")).toBeTruthy();
});

test("My collections navigation updates the browser URL", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp();
  const button = await screen.findByRole("button", { name: "My collections" });
  await act(async () => {
    fireEvent.click(button);
  });
  expect(window.location.pathname).toBe("/mine");
});

// Requirements: moments/FR-001. Signing in replaces the public form with the gallery shell.
test("successful sign in opens the authenticated Moments home", async () => {
  vi.mocked(loadMe).mockResolvedValueOnce(null).mockResolvedValueOnce(me);
  vi.mocked(beginLogin).mockResolvedValue({
    authenticated: true,
    status: "authenticated",
    user: { id: "alice" },
    redirect_to: "/",
  });
  renderMomentsApp();
  await submitLogin();
  expect(await screen.findByTestId("moments-home")).toBeTruthy();
});

test("sign in displays the authenticator code prompt when MFA is required", async () => {
  vi.mocked(loadMe).mockResolvedValue(null);
  vi.mocked(beginLogin).mockResolvedValue({
    authenticated: false,
    status: "mfa_required",
    user: { id: "" },
    conversation: {
      id: "mfa-pending",
      sequence: 1,
      prompt: "LiteNAS verification code:",
      secret: true,
      otp: true,
      expires_at: "2026-12-21T16:00:00Z",
    },
  });
  renderMomentsApp();
  await submitLogin();
  expect(await screen.findByRole("textbox", { name: /Verification code/ })).toBeTruthy();
});

test("an anonymous gallery link keeps its destination on the login URL", async () => {
  const galleryPath = "/galleries/00000000-0000-4000-8000-000000000001";
  window.history.replaceState({}, "", galleryPath);
  vi.mocked(loadMe).mockResolvedValue(null);
  renderMomentsApp();
  await screen.findByTestId("moments-login");
  expect(window.location.search).toBe(`?redirect_to=${encodeURIComponent(galleryPath)}`);
});

test("the login page uses the language selected before sign-in", async () => {
  window.localStorage.setItem(languageStorageKey, "da");
  vi.mocked(loadMe).mockResolvedValue(null);
  renderMomentsApp();
  expect(await screen.findByRole("heading", { name: "Log ind på Moments" })).toBeTruthy();
});

test("sign in returns to the gallery from a reloadable login URL", async () => {
  const galleryPath = "/galleries/00000000-0000-4000-8000-000000000001";
  window.history.replaceState({}, "", `/login?redirect_to=${encodeURIComponent(galleryPath)}`);
  vi.mocked(loadMe).mockResolvedValueOnce(null).mockResolvedValueOnce(me);
  vi.mocked(beginLogin).mockResolvedValue({
    authenticated: true,
    status: "authenticated",
    user: { id: "alice" },
    redirect_to: galleryPath,
  });
  renderMomentsApp();
  await submitLogin();
  await screen.findByText("Could not open this gallery.");
  expect(window.location.pathname).toBe(galleryPath);
});

// Requirements: moments/FR-001. Failed credentials leave the user on the form.
test("failed sign in shows a visible error", async () => {
  vi.mocked(loadMe).mockResolvedValue(null);
  vi.mocked(beginLogin).mockRejectedValue(new Error("invalid credentials"));
  renderMomentsApp();
  await submitLogin();
  expect(await screen.findByText("Sign in failed.")).toBeTruthy();
});

// Requirements: moments/FR-002. Authenticated users can reach application settings.
test("user menu opens Moments appearance settings", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp();
  await chooseUserAction("user-menu-application-settings-link");
  await waitFor(() => expect(screen.getByTestId("preferences-theme-settings-title")).toBeTruthy());
});

test("administrator can open the dedicated AI settings page and enable offline captions", async () => {
  vi.mocked(loadMe).mockResolvedValue({ ...me, roles: ["admin"] });
  const caption = { name: "ai.captions", value: "disabled", description: "" } as const;
  vi.mocked(loadApplicationSettings).mockResolvedValue([caption]);
  vi.mocked(updateApplicationSetting).mockResolvedValue({ ...caption, value: "local" });
  renderMomentsApp();
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(await screen.findByRole("tab", { name: "AI settings" }));
  fireEvent.click(await screen.findByRole("switch", { name: "Image captions" }));
  await waitFor(() =>
    expect(vi.mocked(updateApplicationSetting)).toHaveBeenCalledWith("ai.captions", "local"),
  );
  expect(window.location.pathname).toBe("/settings/ai");
  expect((screen.getByRole("switch", { name: "Image captions" }) as HTMLInputElement).checked).toBe(
    true,
  );
});

test("settings sidebar opens gallery preferences", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp();
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(screen.getByRole("tab", { name: "Gallery" }));
  expect(screen.getByLabelText("Wall tiles per batch")).toBeTruthy();
});

// Requirements: moments-backend/FR-010. Users can maintain their own saved-login list.
test("header friends entry opens the standalone friends page", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp();
  fireEvent.click(await screen.findByTestId("moments-friends-button"));
  expect(screen.getByTestId("moments-friends-page")).toBeTruthy();
  expect(
    await screen.findByText(
      "Manage your database-backed contacts here. Collaboration features will live in this space too.",
    ),
  ).toBeTruthy();
});

test("Moments title returns from settings to the home feed", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp();
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(screen.getByRole("link", { name: "Moments" }));
  expect(await screen.findByTestId("moments-home")).toBeTruthy();
});

test("gallery settings save image concurrency to the user profile", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp();
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(screen.getByRole("tab", { name: "Gallery" }));
  fireEvent.change(screen.getByLabelText("Wall tiles per batch"), {
    target: { value: "12" },
  });
  await waitFor(() =>
    expect(saveGallerySettings).toHaveBeenCalledWith(
      expect.objectContaining({
        maxConcurrentImageLoads: 12,
        imageUiCooldownMs: 500,
      }),
    ),
  );
});

test("gallery settings load the user's saved concurrency", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp(12);
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(screen.getByRole("tab", { name: "Gallery" }));
  await waitFor(() =>
    expect(screen.getByLabelText("Wall tiles per batch")).toHaveProperty("value", "12"),
  );
});

test("gallery settings use the default cooldown when a profile has no saved value", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp(12);
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(screen.getByRole("tab", { name: "Gallery" }));
  await waitFor(() =>
    expect(screen.getByLabelText("Gallery loading interval (ms)")).toHaveProperty("value", "500"),
  );
});

test("gallery settings load the user's saved image UI cooldown", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp(12, 175);
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(screen.getByRole("tab", { name: "Gallery" }));
  await waitFor(() =>
    expect(screen.getByLabelText("Gallery loading interval (ms)")).toHaveProperty("value", "175"),
  );
});

test("gallery settings save the image UI cooldown with the current concurrency", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp(12, 100);
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(screen.getByRole("tab", { name: "Gallery" }));
  fireEvent.change(screen.getByLabelText("Gallery loading interval (ms)"), {
    target: { value: "1500" },
  });
  await waitFor(() =>
    expect(saveGallerySettings).toHaveBeenCalledWith(
      expect.objectContaining({
        maxConcurrentImageLoads: 12,
        imageUiCooldownMs: 1500,
      }),
    ),
  );
});

test("gallery settings save the carousel preview cap", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp();
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(screen.getByRole("tab", { name: "Gallery" }));
  fireEvent.change(screen.getByLabelText("Maximum mounted carousel previews"), {
    target: { value: "48" },
  });
  await waitFor(() =>
    expect(saveGallerySettings).toHaveBeenCalledWith(
      expect.objectContaining({ carouselMaxPreviews: 48, carouselPreloadCount: 3 }),
    ),
  );
});

test("gallery settings save the carousel preview count", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp();
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(screen.getByRole("tab", { name: "Gallery" }));
  fireEvent.change(screen.getByLabelText("Next carousel previews per interval"), {
    target: { value: "5" },
  });
  await waitFor(() =>
    expect(saveGallerySettings).toHaveBeenCalledWith(
      expect.objectContaining({ carouselMaxPreviews: 60, carouselPreloadCount: 5 }),
    ),
  );
});

// Requirements: moments/FR-002. Authenticated users can inspect their profile.
test("user menu opens the shared profile screen", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp();
  await chooseUserAction("user-menu-profile-link");
  expect(screen.getByTestId("preferences-profile-page")).toBeTruthy();
});

// Requirements: moments/FR-002. Account security is reachable from settings.
test("settings exposes password change on the security tab", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp();
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(screen.getByRole("tab", { name: "Security" }));
  expect(await screen.findByTestId("password-change-start")).toBeTruthy();
});

// Requirements: moments/FR-001. A successful logout returns to the public sign-in form.
test("logging out closes the authenticated shell", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  vi.mocked(logout).mockResolvedValue(undefined);
  renderMomentsApp();
  await chooseUserAction("user-menu-logout-button");
  expect(await screen.findByTestId("moments-login")).toBeTruthy();
});

test("an expired session returns Moments to sign in", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  renderMomentsApp();
  await screen.findByTestId("moments-home");
  fireEvent(window, new Event("lite-nas-moments-session-expired"));
  expect(await screen.findByTestId("moments-login")).toBeTruthy();
});

// Requirements: moments/FR-001. A failed logout keeps the user informed.
test("failed logout reports an error", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  vi.mocked(logout).mockRejectedValue(new Error("logout unavailable"));
  renderMomentsApp();
  await chooseUserAction("user-menu-logout-button");
  await chooseUserAction("user-menu-application-settings-link");
  expect(await screen.findByText("Sign out failed.")).toBeTruthy();
});

// Requirements: moments/FR-002. Applying a light appearance saves the user preference.
test("appearance changes are saved to the shared user profile", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  vi.mocked(saveSharedMode).mockResolvedValue(undefined);
  renderMomentsApp();
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(screen.getByRole("switch", { name: "Dark" }));
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Apply" }));
  });
  await waitFor(() => expect(saveSharedMode).toHaveBeenCalledWith("light"));
});

// Requirements: moments/FR-002. Failed preference writes leave a visible warning.
test("appearance save failure reports its local fallback", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  vi.mocked(saveSharedMode).mockRejectedValue(new Error("File Service unavailable"));
  renderMomentsApp();
  await chooseUserAction("user-menu-application-settings-link");
  fireEvent.click(screen.getByRole("switch", { name: "Dark" }));
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Apply" }));
  });
  expect(
    await screen.findByText("Saved in this browser, but the user file could not be updated."),
  ).toBeTruthy();
});

test("a signed-in non-administrator can open the read-only background queue", async () => {
  vi.mocked(loadMe).mockResolvedValue(me);
  vi.mocked(loadMomentsQueue).mockResolvedValue({
    items: [
      {
        id: "task",
        galleryId: "gallery",
        galleryName: "Shared trip",
        type: "VECTOR",
        worker: "vectors",
        user: "bob",
        force: false,
        createdAt: "2026-11-30T10:00:00Z",
      },
    ],
  });
  renderMomentsApp();

  await chooseUserAction("user-menu-background-workers-link");

  expect(await screen.findByText(/Shared trip/)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Clear pending tasks" })).toBeNull();
});
