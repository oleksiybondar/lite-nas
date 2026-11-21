import { languageStorageKey } from "@lite-nas/language";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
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
                status: "Up 2 hours",
                is_lite_nas: true,
              },
            ]
          : [],
      }),
    "/api/docker/images": () =>
      Response.json({
        success: true,
        data: [
          { id: imageID, repo_tags: null, size: 1048576, in_use: false, is_lite_nas: liteNAS },
        ],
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
  window.history.replaceState({}, "", "/");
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
  window.history.replaceState({}, "", "/apps/docker-manager/images/");
  stubGateway("docker");
  render(<App />);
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
  window.history.replaceState({}, "", "/apps/docker-manager/images/");
  stubGateway("docker", null, true);
  render(<App />);
  expect(await screen.findByText("LiteNAS")).toBeInTheDocument();
});

// Requirements: docker-manager/FR-006.
test("running container cards show Docker-reported uptime", async () => {
  stubGateway("docker", null, true);
  render(<App />);
  expect(await screen.findByText("Uptime: Up 2 hours")).toBeInTheDocument();
});

// Requirements: docker-manager/FR-006.
test("container icon actions retain accessible names", async () => {
  stubGateway("docker", null, true);
  render(<App />);
  expect(await screen.findByRole("button", { name: "Stop /lite-nas-example" })).toBeEnabled();
});

// Requirements: docker-manager/FR-006.
test("image cards show a readable image size", async () => {
  window.history.replaceState({}, "", "/apps/docker-manager/images/");
  stubGateway("docker");
  render(<App />);
  expect(await screen.findByText("Size: 1 MiB")).toBeInTheDocument();
});

// Requirements: docker-manager/FR-006.
test("search filters loaded container cards in memory", async () => {
  stubGateway("docker", null, true);
  render(<App />);
  await screen.findByText("Uptime: Up 2 hours");
  fireEvent.change(screen.getByRole("textbox", { name: "Search Docker inventory" }), {
    target: { value: "missing-container" },
  });
  expect(screen.getByText("No matching items.")).toBeInTheDocument();
});

// Requirements: docker-manager/FR-006.
test("search does not request a new inventory", async () => {
  stubGateway("docker", null, true);
  render(<App />);
  await screen.findByText("Uptime: Up 2 hours");
  fireEvent.change(screen.getByRole("textbox", { name: "Search Docker inventory" }), {
    target: { value: "missing-container" },
  });
  const requests = vi
    .mocked(fetch)
    .mock.calls.filter(([path]) => String(path) === "/api/docker/containers");
  expect(requests).toHaveLength(1);
});

// Requirements: docker-manager/FR-006.
test("refresh is an accessible icon action", async () => {
  stubGateway("docker");
  render(<App />);
  expect(await screen.findByRole("button", { name: "Refresh" })).toBeInTheDocument();
});

// Requirements: docker-manager/FR-007.
test("cleanup does not call Docker until confirmed", async () => {
  stubGateway("docker");
  vi.stubGlobal(
    "confirm",
    vi.fn(() => false),
  );
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Clean up stopped containers" }));
  expect(vi.mocked(fetch).mock.calls.some(([path]) => String(path).endsWith("/prune"))).toBe(false);
});

// Requirements: docker-manager/FR-008.
test("container view opens the create form", async () => {
  stubGateway("docker");
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Create container" }));
  expect(screen.getByRole("textbox", { name: "Image reference" })).toBeInTheDocument();
});

// Requirements: docker-manager/FR-008.
test("create form sends a selected image", async () => {
  stubGateway("docker");
  const inventoryFetch = fetch;
  const fetchMock = vi.fn(async (input: RequestInfo | URL, options?: RequestInit) =>
    String(input) === "/api/docker/containers" && options?.method === "POST"
      ? Response.json({ success: true, completed: true })
      : inventoryFetch(input, options),
  );
  vi.stubGlobal("fetch", fetchMock);
  render(<App />);
  fireEvent.click(await screen.findByRole("button", { name: "Create container" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Image reference" }), {
    target: { value: "example/image:latest" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Create and start" }));
  await waitFor(() =>
    expect(
      fetchMock.mock.calls.some(
        ([path, options]) =>
          String(path) === "/api/docker/containers" && options?.method === "POST",
      ),
    ).toBe(true),
  );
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
