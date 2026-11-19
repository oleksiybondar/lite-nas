import { languageStorageKey } from "@lite-nas/language";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "../src/App";

const imageID = `sha256:${"b".repeat(64)}`;

/** Stubs the browser's same-origin gateway and profile endpoints. */
const stubGateway = (role = "", profile: object | null = null, liteNAS = false): void => {
  const responses: Record<string, () => Response> = {
    "/f/profile/ui": () => (profile ? Response.json(profile) : new Response(null, { status: 404 })),
    "/api/auth/me": () =>
      Response.json({ success: true, data: { authenticated: true, roles: role ? [role] : [] } }),
    "/api/docker/containers": () =>
      Response.json({
        success: true,
        data: liteNAS
          ? [
              {
                id: "a".repeat(64),
                names: ["/lite-nas-example"],
                image: "lite-nas/example:latest",
                image_id: imageID,
                state: "running",
                status: "Up",
                is_lite_nas: true,
              },
            ]
          : [],
      }),
    "/api/docker/images": () =>
      Response.json({
        success: true,
        data: [{ id: imageID, repo_tags: null, size: 1, in_use: false, is_lite_nas: liteNAS }],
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
});

// Requirements: docker-manager/SR-001.
test("default language is English before Docker authorization", async () => {
  stubGateway();
  render(<App />);
  expect(await screen.findByRole("heading", { name: "Containers" })).toBeInTheDocument();
});

// Requirements: docker-manager/SR-001.
test("unauthorized users cannot see management controls", async () => {
  stubGateway("lite-nas-operator");
  render(<App />);
  expect(
    await screen.findByText("Docker access requires sudo or docker group membership."),
  ).toBeInTheDocument();
});

// Requirements: docker-manager/FR-002.
test("all-images inventory displays untagged images", async () => {
  stubGateway("docker");
  render(<App />);
  fireEvent.click(await screen.findByTestId("docker-images-tab"));
  expect(await screen.findByText("Untagged image")).toBeInTheDocument();
});

// Requirements: docker-manager/FR-005.
test("LiteNAS containers display the ownership chip", async () => {
  stubGateway("docker", null, true);
  render(<App />);
  expect(await screen.findByText("LiteNAS")).toBeInTheDocument();
});

// Requirements: docker-manager/FR-005.
test("LiteNAS images display the ownership chip", async () => {
  stubGateway("docker", null, true);
  render(<App />);
  fireEvent.click(await screen.findByTestId("docker-images-tab"));
  expect(await screen.findByText("LiteNAS")).toBeInTheDocument();
});

// Requirements: docker-manager/IR-003.
test("language selector changes the standalone app to Ukrainian", async () => {
  stubGateway();
  render(<App />);
  fireEvent.click(await screen.findByTestId("language-selector"));
  fireEvent.click(await screen.findByText("Українська"));
  expect(await screen.findByRole("heading", { name: "Контейнери" })).toBeInTheDocument();
});

// Requirements: docker-manager/IR-003.
test("signed-in profile language is loaded", async () => {
  stubGateway("docker", { preferredMode: "dark", preferredLanguage: "da" });
  render(<App />);
  expect(await screen.findByRole("heading", { name: "Containere" })).toBeInTheDocument();
});

// Requirements: docker-manager/IR-003.
test("missing profile keeps browser language selection", async () => {
  localStorage.setItem(languageStorageKey, "uk");
  stubGateway("docker");
  render(<App />);
  expect(await screen.findByRole("heading", { name: "Контейнери" })).toBeInTheDocument();
});
