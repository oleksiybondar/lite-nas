import { languageStorageKey } from "@lite-nas/language";
import { saveDockerInventoryPageSize } from "@lite-nas/settings";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "../src/App";
import type { DockerContainer } from "../src/schemas";

const imageID = `sha256:${"b".repeat(64)}`;

/** Returns the network visible in the Docker inventory fixture. */
const networkInventoryResponse = (): Response =>
  Response.json({
    success: true,
    data: [
      {
        id: "network-id",
        name: "test-net",
        driver: "bridge",
        scope: "local",
        subnets: ["172.18.0.0/16"],
        internal: false,
        is_lite_nas: false,
      },
    ],
  });

/** Stubs the browser's same-origin gateway and profile endpoints. */
const stubGateway = (
  role = "",
  profile: object | null = null,
  liteNAS = false,
  { inventoryCount, usage }: { inventoryCount?: number; usage?: DockerContainer["usage"] } = {},
): void => {
  const responses: Record<string, () => Response> = {
    "/f/profile/ui": () => (profile ? Response.json(profile) : new Response(null, { status: 404 })),
    "/api/auth/me": () =>
      Response.json({
        success: true,
        data: { authenticated: true, roles: role ? [role] : [] },
      }),
    "/api/docker/containers": () =>
      Response.json({
        success: true,
        data: Array.from({ length: inventoryCount ?? (liteNAS ? 1 : 0) }, (_, index) => ({
          id: (index + 1).toString(16).padStart(64, "a"),
          names: [index === 0 ? "/lite-nas-example" : `/container-${index + 1}`],
          image: "lite-nas/example:latest",
          image_id: imageID,
          state: "running",
          status: "Up 2 hours",
          usage,
          is_lite_nas: liteNAS,
        })),
      }),
    "/api/docker/networks": networkInventoryResponse,
    "/api/docker/networks/prune": () => Response.json({ success: true, completed: true }),
    "/api/docker/images": () =>
      Response.json({
        success: true,
        data: Array.from({ length: inventoryCount ?? 1 }, (_, index) => ({
          id: `sha256:${(index + 11).toString(16).padStart(64, "b")}`,
          repo_tags: index === 0 ? null : [`example:image-${index + 1}`],
          size: 1048576,
          in_use: false,
          is_lite_nas: liteNAS,
        })),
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
  expect(await screen.findByText("Up 2 hours")).toBeInTheDocument();
});

// Requirements: docker-manager/FR-009.
test.each(["125.5%", "1 MiB", "0 B"])("running container cards show %s", async (value) => {
  stubGateway("docker", null, true, {
    usage: { cpu_percent: 125.5, ram_bytes: 1048576, swap_bytes: 0 },
  });
  render(<App />);
  expect(await screen.findByText(value)).toBeInTheDocument();
});

// Requirements: docker-manager/FR-009.
test("running container cards show when swap usage is unavailable", async () => {
  stubGateway("docker", null, true);
  render(<App />);
  const swapLabel = await screen.findByText("Swap usage:");
  expect(swapLabel.nextElementSibling).toHaveTextContent("Unavailable");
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
  await screen.findByText("Up 2 hours");
  fireEvent.change(screen.getByRole("textbox", { name: "Search Docker inventory" }), {
    target: { value: "missing-container" },
  });
  expect(screen.getByText("No matching items.")).toBeInTheDocument();
});

// Requirements: docker-manager/FR-006.
test("search does not request a new inventory", async () => {
  stubGateway("docker", null, true);
  render(<App />);
  await screen.findByText("Up 2 hours");
  fireEvent.change(screen.getByRole("textbox", { name: "Search Docker inventory" }), {
    target: { value: "missing-container" },
  });
  const requests = vi
    .mocked(fetch)
    .mock.calls.filter(([path]) => String(path) === "/api/docker/containers");
  expect(requests).toHaveLength(1);
});

/** Inventory fixtures and labels used to exercise both standalone routes. */
const paginationViews = [
  {
    view: "containers",
    cardLabel: "Up 2 hours",
    lastHeading: "/container-51",
    query: "container-",
    firstMatch: "/container-2",
  },
  {
    view: "images",
    cardLabel: "Size: 1 MiB",
    lastHeading: "example:image-51",
    query: "example:",
    firstMatch: "example:image-2",
  },
] as const;

/** Opens the standalone inventory with enough cards to navigate between pages. */
const renderPaginatedInventory = (view: "containers" | "images", count: number): void => {
  window.history.replaceState({}, "", `/apps/docker-manager/${view}/`);
  stubGateway("docker", null, true, { inventoryCount: count });
  render(<App />);
};

// Requirements: docker-manager/FR-006.
test.each(paginationViews)("$view defaults to 50 items per page", async ({ view, cardLabel }) => {
  const otherView = view === "containers" ? "images" : "containers";
  saveDockerInventoryPageSize(otherView, 25);
  renderPaginatedInventory(view, 51);
  expect(await screen.findAllByText(cardLabel)).toHaveLength(50);
});

// Requirements: docker-manager/FR-006.
test.each(paginationViews)("$view uses its saved page size", async ({ view, cardLabel }) => {
  saveDockerInventoryPageSize(view, 25);
  renderPaginatedInventory(view, 51);
  expect(await screen.findAllByText(cardLabel)).toHaveLength(25);
});

// Requirements: docker-manager/FR-006.
test.each(paginationViews)(
  "$view shows the remaining items on the next page",
  async ({ view, lastHeading }) => {
    renderPaginatedInventory(view, 51);
    fireEvent.click(await screen.findByRole("button", { name: "Next page" }));
    expect(screen.getByRole("heading", { name: lastHeading })).toBeVisible();
  },
);

// Requirements: docker-manager/FR-006.
test.each(paginationViews)(
  "$view search starts from the first page of filtered results",
  async ({ view, query, firstMatch }) => {
    renderPaginatedInventory(view, 52);
    fireEvent.click(await screen.findByRole("button", { name: "Next page" }));
    fireEvent.change(screen.getByRole("textbox", { name: "Search Docker inventory" }), {
      target: { value: query },
    });
    expect(screen.getByRole("heading", { name: firstMatch, exact: true })).toBeVisible();
  },
);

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

// Requirements: docker-manager/FR-010.
test("network cards display configured subnets", async () => {
  window.history.replaceState({}, "", "/apps/docker-manager/networks/");
  stubGateway("docker");
  render(<App />);
  expect(await screen.findByText("Subnets: 172.18.0.0/16")).toBeInTheDocument();
});

// Requirements: docker-manager/FR-010.
test.each([false, true])(
  "network cleanup posts only when confirmation is %s",
  async (confirmed) => {
    window.history.replaceState({}, "", "/apps/docker-manager/networks/");
    stubGateway("docker");
    vi.stubGlobal(
      "confirm",
      vi.fn(() => confirmed),
    );
    render(<App />);
    await screen.findByText("Subnets: 172.18.0.0/16");
    fireEvent.click(screen.getByTestId("docker-prune-networks"));
    const button = screen.getByTestId("docker-prune-networks");
    await waitFor(() => {
      if (button.hasAttribute("disabled")) throw new Error("Cleanup is still pending");
    });
    const calls = vi.mocked(fetch).mock.calls.filter(([path]) => String(path).endsWith("/prune"));
    expect(calls.map(([path, options]) => [path, options?.method])).toEqual(
      confirmed ? [["/api/docker/networks/prune", "POST"]] : [],
    );
  },
);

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
