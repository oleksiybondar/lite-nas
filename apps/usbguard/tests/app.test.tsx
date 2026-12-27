import { languageStorageKey } from "@lite-nas/language";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "../src/App";

/** Stubs the same-origin principal, profile, and USBGuard endpoints. */
const stubGateway = (role = "", profile: object | null = null): void => {
  const responses: Record<string, () => Response> = {
    "/f/profile/ui": () => (profile ? Response.json(profile) : new Response(null, { status: 404 })),
    "/api/auth/me": () =>
      Response.json({ success: true, data: { authenticated: true, roles: role ? [role] : [] } }),
    "/api/usbguard/devices": () =>
      Response.json({
        success: true,
        timestamp: "now",
        data: '1: block id 1234:abcd name "USB Drive" hash "abcdef"',
      }),
    "/api/usbguard/devices/1/allow": () =>
      Response.json({ success: true, completed: true, timestamp: "now" }),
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
});

// Requirements: security-apps/IR-002.
test("default language is English before authorization", async () => {
  stubGateway();
  render(<App />);
  expect(
    await screen.findByText("Security access requires a security or administrator role."),
  ).toBeInTheDocument();
});

// Requirements: security-apps/IR-002.
test("authorized users see the USBGuard device inventory", async () => {
  stubGateway("lite-nas-security");
  render(<App />);
  expect(await screen.findByText("USB Drive")).toBeInTheDocument();
});

// Requirements: security-apps/IR-002.
test("authorized users see one USB devices heading", async () => {
  stubGateway("lite-nas-security");
  render(<App />);
  await screen.findByText("USB Drive");
  expect(screen.getAllByRole("heading", { name: "USB devices" })).toHaveLength(1);
});

// Requirements: security-apps/IR-002.
test("USBGuard action posts a validated decision", async () => {
  stubGateway("sudo");
  render(<App />);
  fireEvent.click(await screen.findByTestId("usb-device-allow-1"));
  fireEvent.click(await screen.findByRole("button", { name: "Allow" }));
  expect(vi.mocked(fetch)).toHaveBeenCalledWith(
    "/api/usbguard/devices/1/allow",
    expect.objectContaining({ body: '{"permanent":false}', method: "POST" }),
  );
});

// Requirements: security-apps/IR-002.
test("language selector switches to Ukrainian", async () => {
  stubGateway();
  render(<App />);
  fireEvent.click(await screen.findByTestId("language-selector"));
  fireEvent.click(await screen.findByText("Українська"));
  expect(
    await screen.findByText("Для доступу потрібна роль безпеки або адміністратора."),
  ).toBeInTheDocument();
});

// Requirements: security-apps/IR-002.
test("stored profile language is loaded", async () => {
  stubGateway("", { preferredMode: "dark", preferredLanguage: "da" });
  render(<App />);
  expect(
    await screen.findByText("Sikkerhedsadgang kræver en sikkerheds- eller administratorrolle."),
  ).toBeInTheDocument();
});

// Requirements: security-apps/IR-002.
test("missing profile keeps browser language", async () => {
  localStorage.setItem(languageStorageKey, "uk");
  stubGateway();
  render(<App />);
  expect(
    await screen.findByText("Для доступу потрібна роль безпеки або адміністратора."),
  ).toBeInTheDocument();
});
