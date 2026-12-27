// Requirements: backup-restore/IR-004.
import { languageStorageKey } from "@lite-nas/language";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "../src/App";

vi.mock("@pages/BackupRestorePage", () => ({
  BackupRestorePage: () => <div data-testid="backup-workflow">Backup workflow</div>,
}));

/** Stubs the session and shared profile responses for the standalone gate. */
const stubGateway = (role = "", profile: object | null = null): void => {
  const responses: Record<string, () => Response> = {
    "/f/profile/ui": () => (profile ? Response.json(profile) : new Response(null, { status: 404 })),
    "/api/auth/me": () =>
      Response.json({ success: true, data: { authenticated: true, roles: role ? [role] : [] } }),
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL): Promise<Response> => {
      const respond = responses[String(input)];
      if (!respond) throw new Error(`Unexpected request: ${String(input)}`);
      return respond();
    }),
  );
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  sessionStorage.clear();
});

test("unauthorized users cannot mount the backup workflow", async () => {
  stubGateway("lite-nas-security");
  render(<App />);
  expect(
    await screen.findByText("Backup and Restore access requires an administrator or sudo role."),
  ).toBeInTheDocument();
});

test.each(["admin", "sudo"])("%s users can mount the backup workflow", async (role) => {
  stubGateway(role);
  render(<App />);
  expect(await screen.findByTestId("backup-workflow")).toBeInTheDocument();
});

test("authorized users see one Backup and restore heading", async () => {
  stubGateway("admin");
  render(<App />);
  await screen.findByTestId("backup-workflow");
  expect(screen.getAllByRole("heading", { name: "Backup and restore" })).toHaveLength(1);
});

test("language selector switches to Ukrainian", async () => {
  stubGateway();
  render(<App />);
  fireEvent.click(await screen.findByTestId("language-selector"));
  fireEvent.click(await screen.findByText("Українська"));
  expect(
    await screen.findByText(
      "Доступ до резервного копіювання та відновлення потребує ролі адміністратора або sudo.",
    ),
  ).toBeInTheDocument();
});

test("stored Danish profile language is loaded", async () => {
  stubGateway("", { preferredMode: "dark", preferredLanguage: "da" });
  render(<App />);
  expect(
    await screen.findByText(
      "Adgang til sikkerhedskopiering og gendannelse kræver administrator- eller sudo-rolle.",
    ),
  ).toBeInTheDocument();
});

test("missing profile keeps browser language", async () => {
  localStorage.setItem(languageStorageKey, "uk");
  stubGateway();
  render(<App />);
  expect(
    await screen.findByText(
      "Доступ до резервного копіювання та відновлення потребує ролі адміністратора або sudo.",
    ),
  ).toBeInTheDocument();
});
