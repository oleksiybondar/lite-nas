import { LanguageProvider, languageStorageKey, useLanguage } from "@lite-nas/language";
import { NetworkTopology } from "@lite-nas/network-topology";
import { saveDockerInventoryPageSize } from "@lite-nas/settings";
import { SharedThemeProvider } from "@lite-nas/theme/SharedThemeProvider";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "../src/App";
import { intendedTopology } from "../src/intendedTopology";
import type { DockerContainer } from "../src/schemas";

const imageID = `sha256:${"b".repeat(64)}`;

/** Returns the network visible in the Docker inventory fixture. */
const networkInventoryResponse = (): Response =>
  Response.json({
    success: true,
    host_interfaces: [
      { name: "test-br", addresses: ["172.18.0.1/16"] },
      { name: "eth0", master: "test-br" },
    ],
    data: [
      {
        id: "network-id",
        name: "test-net",
        driver: "bridge",
        host_interface: "test-br",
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
  {
    inventoryCount,
    usage,
    networks,
  }: {
    inventoryCount?: number;
    usage?: DockerContainer["usage"];
    networks?: DockerContainer["networks"];
  } = {},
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
          networks,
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
          in_use: Boolean(networks?.length),
          networks,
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

test("topology places one container between the bridges it shares", async () => {
  window.history.replaceState({}, "", "/apps/docker-manager/topology/");
  stubGateway("docker", null, true, {
    networks: [
      { network_id: "network-id", name: "test-net", ipv4: "172.18.0.2" },
      { network_id: "other-id", name: "other-net", ipv6: "fd00::2" },
    ],
  });
  render(<App />);
  const canvas = await screen.findByTestId("docker-topology-canvas");
  const machine = within(canvas).getByRole("link", { name: "lite-nas-example" });
  expect(within(canvas).getAllByRole("link", { name: "lite-nas-example" })).toHaveLength(1);
  const links = [
    ...canvas.querySelectorAll(`[data-target="${machine.getAttribute("data-node-id")}"]`),
  ];
  expect(links.map((link) => link.getAttribute("data-source"))).toEqual(["other-id", "network-id"]);
  expect(within(canvas).getByText("172.18.0.2")).toBeVisible();
  expect(within(canvas).getByText("fd00::2")).toBeVisible();
});

test("topology displays live inventory without planned tabs", async () => {
  window.history.replaceState({}, "", "/apps/docker-manager/topology/");
  stubGateway("docker");
  render(<App />);
  expect(await screen.findByRole("link", { name: "test-net" })).toBeVisible();
  expect(screen.queryByRole("tablist")).not.toBeInTheDocument();
});

test.each([
  [true, "LiteNAS container"],
  [false, "Third-party container"],
])("topology matches container provenance %s to its SVG legend color", async (liteNAS, label) => {
  window.history.replaceState({}, "", "/apps/docker-manager/topology/");
  stubGateway("docker", null, liteNAS, { inventoryCount: 1 });
  render(<App />);
  const canvas = await screen.findByTestId("docker-topology-canvas");
  const container = within(canvas).getByRole("link", { name: "lite-nas-example" });
  const legendIcon = within(canvas).getByText(label).previousElementSibling;
  expect(container.querySelector("path")?.getAttribute("stroke")).toBe(
    legendIcon?.getAttribute("stroke"),
  );
});

test("topology disables export when inventory loading fails", async () => {
  window.history.replaceState({}, "", "/apps/docker-manager/topology/");
  stubGateway("docker");
  const gateway = fetch;
  vi.stubGlobal("fetch", (input: RequestInfo | URL, options?: RequestInit) =>
    String(input) === "/api/docker/networks"
      ? Promise.resolve(new Response(null, { status: 500 }))
      : gateway(input, options),
  );
  render(<App />);
  expect(await screen.findByText(/Could not load Docker inventory/)).toBeVisible();
  expect(screen.getByRole("button", { name: "Export SVG" })).toBeDisabled();
});

test("topology colors every connection for each network consistently", async () => {
  window.history.replaceState({}, "", "/apps/docker-manager/topology/");
  stubGateway("docker", null, true, {
    networks: [
      { network_id: "network-id", name: "test-net", ipv4: "172.18.0.2" },
      { network_id: "other-id", name: "other-net", ipv6: "fd00::2" },
    ],
  });
  render(<App />);
  const canvas = await screen.findByTestId("docker-topology-canvas");
  const networkWires = [...canvas.querySelectorAll('[data-network="network-id"] polyline')];
  const otherWire = canvas.querySelector('[data-network="other-id"] polyline');
  const color = networkWires[0]?.getAttribute("stroke");
  expect(networkWires.length).toBeGreaterThan(1);
  expect(new Set(networkWires.map((wire) => wire.getAttribute("stroke")))).toEqual(
    new Set([color]),
  );
  expect(otherWire).not.toHaveAttribute("stroke", color);
  fireEvent.click(within(canvas).getByRole("link", { name: "test-net" }));
  expect(networkWires[0]).toHaveAttribute("stroke", color);
  expect(networkWires[0]).toHaveAttribute("stroke-width", "3");
});

/** Keeps the in-progress planned graph independently testable without exposing it in the app. */
function IntendedTopologyFixture() {
  const { getLabel } = useLanguage();
  return <NetworkTopology title="Intended topology" graph={intendedTopology(getLabel)} />;
}

/** Renders the planned graph solely for its existing regression coverage. */
function renderIntendedTopology(): void {
  render(
    <SharedThemeProvider>
      <LanguageProvider>
        <IntendedTopologyFixture />
      </LanguageProvider>
    </SharedThemeProvider>,
  );
}

test.each([
  { button: "Zoom out", width: "1305px" },
  { button: "Zoom in", width: "2175px" },
])("topology $button scales the diagram", ({ button, width }) => {
  renderIntendedTopology();
  fireEvent.click(screen.getByRole("button", { name: button }));
  expect(screen.getByTestId("docker-topology-canvas")).toHaveStyle({ width });
});

test("topology resets zoom to its original scale", () => {
  renderIntendedTopology();
  fireEvent.click(screen.getByRole("button", { name: "Zoom out" }));
  fireEvent.click(screen.getByRole("button", { name: "Reset zoom" }));
  expect(screen.getByTestId("docker-topology-canvas")).toHaveStyle({ width: "1740px" });
});

test.each([
  { button: "Zoom out", count: 3 },
  { button: "Zoom in", count: 4 },
])("topology limits $button", ({ button, count }) => {
  renderIntendedTopology();
  const control = screen.getByRole("button", { name: button });
  for (let index = 0; index < count; index++) fireEvent.click(control);
  expect(control).toBeDisabled();
});

test("zoom does not alter the exported diagram dimensions", () => {
  renderIntendedTopology();
  fireEvent.click(screen.getByRole("button", { name: "Zoom out" }));
  expect(screen.getByTestId("docker-topology-canvas")).toHaveAttribute("width", "1740");
});

test.each(["host", "operational", "nats"])("topology enlarges node %s", (id) => {
  renderIntendedTopology();
  expect(
    screen.getByTestId("docker-topology-canvas").querySelector(`[data-node-id="${id}"] circle`),
  ).toHaveAttribute("r", "30");
});

test("intended topology places the Moments API and four workers on the Moments bridge", async () => {
  renderIntendedTopology();
  const canvas = await screen.findByTestId("docker-topology-canvas");
  expect(
    [...canvas.querySelectorAll('[data-source="nats"]')].map((wire) =>
      wire.getAttribute("data-target"),
    ),
  ).toEqual(["operational", "security", "models"]);
  expect(canvas.querySelector('[data-node-id="models"]')).toHaveTextContent("lite-nas-moments");
  expect(canvas.querySelectorAll('[data-source="models"]')).toHaveLength(5);
  expect(
    canvas.querySelector('[data-source="models"][data-target="lite-nas-moments-media-processor"]'),
  ).toBeInTheDocument();
});

test("intended topology shows host internet access and local service dependencies", async () => {
  renderIntendedTopology();
  const canvas = await screen.findByTestId("docker-topology-canvas");
  expect(canvas.querySelector('[data-source="host"][data-target="internet"]')).toBeInTheDocument();
  for (const notifier of ["security-email", "system-email"]) {
    expect(
      canvas.querySelector(`[data-source="${notifier}"][data-target="smtp"]`),
    ).toHaveTextContent("SMTP");
  }
  expect(
    canvas.querySelector('[data-source="smtp"][data-target="smtp-relay"]'),
  ).toBeInTheDocument();
  expect(
    canvas.querySelector('[data-source="smtp-relay"][data-target="lite-nas-postfix"]'),
  ).toBeInTheDocument();
  expect(
    canvas.querySelector('[data-source="host-bridge"][data-target="nginx"]'),
  ).toBeInTheDocument();
  expect(
    canvas.querySelector('[data-source="cloud-bridge"][data-target="nginx"]'),
  ).toHaveTextContent("HTTP");
  expect(
    canvas.querySelector('[data-source="tail-bridge"][data-target="nginx"]'),
  ).toHaveTextContent("HTTPS");
  expect(canvas.querySelector('[data-source="tail-bridge"][data-target="host"]')).toHaveTextContent(
    /^SSH$/,
  );
  const logSocket = canvas.querySelector('[data-source="host"][data-target="log-analysis"]');
  expect(logSocket).toHaveTextContent("rsyslog · Unix socket");
  expect(logSocket?.querySelector("polyline")).toHaveAttribute("stroke-dasharray", "5 4");
  expect(
    canvas.querySelector('[data-source="security"][data-target="log-analysis"]'),
  ).toBeInTheDocument();
  expect(canvas.querySelector('[data-source="host"][data-target="monitors"]')).toHaveTextContent(
    "Host file mounts",
  );
});

test("the sharing containers show their embedded managers and operational NATS links", async () => {
  renderIntendedTopology();
  const canvas = await screen.findByTestId("docker-topology-canvas");
  for (const protocol of ["samba", "nfs"]) {
    const container = canvas.querySelector(`[data-node-id="${protocol}"]`);
    expect(container?.querySelectorAll("text")[1]).toHaveTextContent(`${protocol}-manager`);
    expect(
      canvas.querySelector(`[data-source="operational"][data-target="${protocol}"]`),
    ).toBeInTheDocument();
    expect(
      canvas.querySelector(`[data-source="host"][data-target="${protocol}"]`),
    ).toBeInTheDocument();
  }
});

test("topology keeps its snapshot until Refresh is clicked", async () => {
  window.history.replaceState({}, "", "/apps/docker-manager/topology/");
  stubGateway("docker");
  const initialFetch = fetch;
  let changed = false;
  const gateway = vi.fn(async (input: RequestInfo | URL, options?: RequestInit) => {
    const response = await initialFetch(input, options);
    if (!changed || String(input) !== "/api/docker/networks") return response;
    const inventory = await response.json();
    inventory.data[0].name = "renamed-net";
    return Response.json(inventory);
  });
  vi.stubGlobal("fetch", gateway);
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "setTimeout", "clearTimeout"] });
  try {
    await act(async () => {
      render(<App />);
    });
    expect(screen.getByRole("link", { name: "test-net" })).toBeVisible();
    changed = true;
    gateway.mockClear();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5 * 60 * 1000);
    });
    expect(screen.getByRole("link", { name: "test-net" })).toBeVisible();
    expect(gateway).not.toHaveBeenCalled();
  } finally {
    vi.useRealTimers();
  }

  fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
  expect(await screen.findByRole("link", { name: "renamed-net" })).toBeVisible();
});

test("topology displays the host bridge address and the interface attached to that bridge", async () => {
  window.history.replaceState({}, "", "/apps/docker-manager/topology/");
  stubGateway("docker");
  render(<App />);
  const canvas = await screen.findByTestId("docker-topology-canvas");
  expect(within(canvas).getByText("172.18.0.1/16")).toBeInTheDocument();
  expect(
    canvas.querySelector('[data-source="interface:eth0"][data-target="network-id"]'),
  ).toBeInTheDocument();
});

test("live topology omits the host link for an internal bridge without a host address", async () => {
  window.history.replaceState({}, "", "/apps/docker-manager/topology/");
  stubGateway("docker");
  const gateway = fetch;
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, options?: RequestInit) => {
    const response = await gateway(input, options);
    if (String(input) !== "/api/docker/networks") return response;
    const inventory = await response.json();
    inventory.data[0].internal = true;
    inventory.host_interfaces = [{ name: "test-br" }];
    return Response.json(inventory);
  });
  render(<App />);
  const canvas = await screen.findByTestId("docker-topology-canvas");
  const bridge = await within(canvas).findByRole("link", { name: "test-net" });
  expect(
    canvas.querySelector(
      `[data-source="docker-host"][data-target="${bridge.getAttribute("data-node-id")}"]`,
    ),
  ).toBeNull();
});

test("image cards show the network and address reported for their containers", async () => {
  window.history.replaceState({}, "", "/apps/docker-manager/images/");
  stubGateway("docker", null, false, {
    networks: [{ network_id: "network-id", name: "test-net", ipv4: "172.18.0.2" }],
  });
  render(<App />);
  expect(await screen.findByText("test-net · 172.18.0.2")).toBeInTheDocument();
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
