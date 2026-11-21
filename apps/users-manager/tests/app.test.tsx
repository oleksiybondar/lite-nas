import { languageStorageKey } from "@lite-nas/language";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "../src/App";

/** Supplies the same-origin profile, principal, and account inventory responses. */
const stubGateway = (role: string, profile: object | null = null): void => {
  const responses: Record<string, () => Response> = {
    "/f/profile/ui": () => (profile ? Response.json(profile) : new Response(null, { status: 404 })),
    "/api/auth/me": () =>
      Response.json({ success: true, data: { authenticated: true, roles: role ? [role] : [] } }),
    "/api/users": () => Response.json({ success: true, data: { users: [], groups: [] } }),
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, options?: RequestInit): Promise<Response> => {
      const path = String(input);
      if (path === "/f/profile/ui" && options?.method === "PUT") return Response.json({});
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
  window.history.replaceState({}, "", "/");
});

// Requirements: users-manager/FR-001.
test("administrator sees the standalone Users inventory", async () => {
  window.history.replaceState({}, "", "/apps/users-manager/users/");
  stubGateway("admin");
  render(<App />);
  expect(await screen.findByRole("heading", { name: "Users" })).toBeInTheDocument();
});

// Requirements: users-manager/FR-001.
test("security officer sees the standalone inventory", async () => {
  window.history.replaceState({}, "", "/apps/users-manager/groups/");
  stubGateway("lite-nas-security");
  render(<App />);
  expect(await screen.findByRole("heading", { name: "Groups" })).toBeInTheDocument();
});

// Requirements: users-manager/FR-001.
test("unauthorized principal cannot see Accounts controls", async () => {
  stubGateway("lite-nas-operator");
  render(<App />);
  expect(
    await screen.findByText("Administrator or security officer access is required."),
  ).toBeInTheDocument();
});

// Requirements: users-manager/FR-001.
test("stored profile language is loaded", async () => {
  window.history.replaceState({}, "", "/apps/users-manager/users/");
  stubGateway("admin", { preferredMode: "dark", preferredLanguage: "da" });
  render(<App />);
  expect(await screen.findByRole("heading", { name: "Brugere" })).toBeInTheDocument();
});

// Requirements: users-manager/FR-001.
test("missing profile retains the browser language", async () => {
  localStorage.setItem(languageStorageKey, "uk");
  window.history.replaceState({}, "", "/apps/users-manager/users/");
  stubGateway("admin");
  render(<App />);
  expect(await screen.findByRole("heading", { name: "Користувачі" })).toBeInTheDocument();
});

// Requirements: users-manager/FR-001.
test("language selector switches the standalone inventory", async () => {
  window.history.replaceState({}, "", "/apps/users-manager/users/");
  stubGateway("admin");
  render(<App />);
  fireEvent.click(await screen.findByTestId("language-selector"));
  fireEvent.click(screen.getByText("Dansk"));
  expect(await screen.findByRole("heading", { name: "Brugere" })).toBeInTheDocument();
});
