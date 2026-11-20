import { languageStorageKey } from "@lite-nas/language";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "../src/App";

/** Stubs the same-origin profile, principal, and task endpoints. */
const stubGateway = (role = "", profile: object | null = null): void => {
  const responses: Record<string, () => Response> = {
    "/f/profile/ui": () => (profile ? Response.json(profile) : new Response(null, { status: 404 })),
    "/api/auth/me": () =>
      Response.json({ success: true, data: { authenticated: true, roles: role ? [role] : [] } }),
    "/api/security/tasks/integrity/info": () =>
      Response.json({
        success: true,
        data: { baseline_available: false, baseline_path: "/var/lib/aide" },
      }),
    "/api/security/tasks/antivirus/info": () =>
      Response.json({
        success: true,
        data: { state: "ready", update_state: "idle", signature_database_count: 1 },
      }),
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL): Promise<Response> => {
      const path = String(input);
      const respond = responses[path];
      if (!respond) throw new Error(`Unexpected request: ${path}`);
      return respond();
    }),
  );
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  sessionStorage.clear();
  window.history.replaceState({}, "", "/");
});

// Requirements: security-apps/IR-001.
test("default language is English before authorization", async () => {
  stubGateway();
  render(<App />);
  expect(
    await screen.findByText("Security access requires a security or administrator role."),
  ).toBeInTheDocument();
});

// Requirements: security-apps/IR-001.
test("authorized integrity page renders the AIDE workflow", async () => {
  stubGateway("lite-nas-security");
  render(<App />);
  expect(await screen.findByText("Generate new baseline")).toBeInTheDocument();
});

// Requirements: security-apps/IR-001.
test("authorized integrity page shows one Integrity heading", async () => {
  stubGateway("lite-nas-security");
  render(<App />);
  await screen.findByText("Generate new baseline");
  expect(screen.getAllByRole("heading", { name: "Integrity" })).toHaveLength(1);
});

// Requirements: security-apps/IR-001.
test("authorized antivirus page renders the ClamAV workflow", async () => {
  window.history.replaceState({}, "", "/apps/security-tasks/antivirus/");
  stubGateway("sudo");
  render(<App />);
  expect(await screen.findByText("Update antivirus signatures")).toBeInTheDocument();
});

// Requirements: security-apps/IR-001.
test("authorized antivirus page shows one Antivirus heading", async () => {
  window.history.replaceState({}, "", "/apps/security-tasks/antivirus/");
  stubGateway("sudo");
  render(<App />);
  await screen.findByText("Update antivirus signatures");
  expect(screen.getAllByRole("heading", { name: "Antivirus" })).toHaveLength(1);
});

// Requirements: security-apps/IR-001.
test("language selector switches to Ukrainian", async () => {
  stubGateway();
  render(<App />);
  fireEvent.click(await screen.findByTestId("language-selector"));
  fireEvent.click(await screen.findByText("Українська"));
  expect(
    await screen.findByText("Для доступу потрібна роль безпеки або адміністратора."),
  ).toBeInTheDocument();
});

// Requirements: security-apps/IR-001.
test("stored profile language is loaded", async () => {
  stubGateway("", { preferredMode: "dark", preferredLanguage: "da" });
  render(<App />);
  expect(
    await screen.findByText("Sikkerhedsadgang kræver en sikkerheds- eller administratorrolle."),
  ).toBeInTheDocument();
});

// Requirements: security-apps/IR-001.
test("missing profile keeps browser language", async () => {
  localStorage.setItem(languageStorageKey, "uk");
  stubGateway();
  render(<App />);
  expect(
    await screen.findByText("Для доступу потрібна роль безпеки або адміністратора."),
  ).toBeInTheDocument();
});
