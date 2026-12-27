import { languageStorageKey } from "@lite-nas/language";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { PropsWithChildren } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "../src/App";

vi.mock("@pages/AutomationPage", () => ({
  AutomationPage: () => <div data-testid="security-workflow">Security workflow</div>,
}));
vi.mock("@pages/OperationalSafetyAutomationPage", () => ({
  OperationalSafetyAutomationPage: () => (
    <div data-testid="operational-workflow">Operational workflow</div>
  ),
}));
vi.mock("@providers/AutomationProvider", () => ({
  AutomationProvider: ({ children }: PropsWithChildren) => <>{children}</>,
}));
vi.mock("@providers/OperationalSafetyAutomationProvider", () => ({
  OperationalSafetyAutomationProvider: ({ children }: PropsWithChildren) => <>{children}</>,
}));

/** Supplies the current host role and shared profile preference to the app. */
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

/** Opens one of the two standalone Automation views. */
const openView = (view: "security" | "operational"): void => {
  window.history.replaceState({}, "", `/apps/automation/${view}/`);
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  sessionStorage.clear();
  window.history.replaceState({}, "", "/");
});

// Requirements: security-automation/IR-001, operational-safety-automation/IR-001.
test("security officers can open Security Automation", async () => {
  openView("security");
  stubGateway("lite-nas-security");
  render(<App />);
  expect(await screen.findByTestId("security-workflow")).toBeInTheDocument();
});

test("security officers cannot open Operational Automation", async () => {
  openView("operational");
  stubGateway("lite-nas-security");
  render(<App />);
  expect(
    await screen.findByText("Operational Automation requires an administrator or sudo role."),
  ).toBeInTheDocument();
});

test.each(["admin", "sudo"])("%s users can open Operational Automation", async (role) => {
  openView("operational");
  stubGateway(role);
  render(<App />);
  expect(await screen.findByTestId("operational-workflow")).toBeInTheDocument();
});

test("unknown Automation views are rejected", async () => {
  window.history.replaceState({}, "", "/apps/automation/unknown/");
  stubGateway("sudo");
  render(<App />);
  expect(await screen.findByText("Unknown Automation view.")).toBeInTheDocument();
});

test("language selector switches to Ukrainian before authorization", async () => {
  openView("operational");
  stubGateway();
  render(<App />);
  fireEvent.click(await screen.findByTestId("language-selector"));
  fireEvent.click(await screen.findByText("Українська"));
  expect(
    await screen.findByText("Для операційної автоматизації потрібна роль адміністратора або sudo."),
  ).toBeInTheDocument();
});

test("stored Danish profile language is loaded", async () => {
  openView("operational");
  stubGateway("", { preferredMode: "dark", preferredLanguage: "da" });
  render(<App />);
  expect(
    await screen.findByText("Driftsautomatisering kræver administrator- eller sudo-rolle."),
  ).toBeInTheDocument();
});

test("missing profile keeps the browser language", async () => {
  openView("operational");
  localStorage.setItem(languageStorageKey, "uk");
  stubGateway();
  render(<App />);
  expect(
    await screen.findByText("Для операційної автоматизації потрібна роль адміністратора або sudo."),
  ).toBeInTheDocument();
});
