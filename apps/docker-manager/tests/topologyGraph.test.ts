import { buildTopologyGraph } from "@lite-nas/network-topology";
import { expect, test } from "vitest";
import { intendedTopology } from "../src/intendedTopology";
import type { DockerContainer } from "../src/schemas";

test("the live graph shows the real host namespace and leaves isolated containers unlinked", () => {
  const container: DockerContainer = {
    id: "a".repeat(64),
    names: ["/host-client"],
    image: "example",
    image_id: `sha256:${"b".repeat(64)}`,
    state: "running",
    status: "Up",
    is_lite_nas: false,
    network_mode: "host",
  };
  const isolated = {
    ...container,
    id: "c".repeat(64),
    names: ["/image-retention"],
    network_mode: "none",
  };
  const graph = buildTopologyGraph({ containers: [container, isolated], networks: [] }, "Host");
  expect(graph.nodes.map(({ name }) => name).sort()).toEqual([
    "Host",
    "host-client",
    "image-retention",
  ]);
  expect(graph.links.map(({ from, to }) => ({ from, to }))).toEqual([
    { from: "docker-host", to: `container:${container.id}` },
  ]);
});

test("live graph assigns bridge and host connections to their network", () => {
  const graph = buildTopologyGraph(
    {
      containers: [
        { id: "host", names: ["host"], network_mode: "host" },
        {
          id: "client",
          names: ["client"],
          networks: [{ network_id: "bridge", name: "bridge" }],
        },
      ],
      networks: [{ id: "bridge", name: "bridge", driver: "bridge", host_interface: "br0" }],
      host_interfaces: [
        { name: "br0", addresses: ["172.18.0.1/16"] },
        { name: "eth0", master: "br0" },
        { name: "eth1" },
      ],
    },
    "Host",
  );
  expect(graph.links.map(({ from, to, network }) => ({ from, to, network }))).toEqual(
    expect.arrayContaining([
      { from: "docker-host", to: "bridge", network: "bridge" },
      { from: "interface:eth0", to: "bridge", network: "bridge" },
      { from: "interface:eth1", to: "docker-host", network: "docker-host" },
      { from: "bridge", to: "container:client", network: "bridge" },
      { from: "docker-host", to: "container:host", network: "docker-host" },
    ]),
  );
});

test("live graph uses compact spacing between container columns and rows", () => {
  const graph = buildTopologyGraph(
    {
      containers: Array.from({ length: 5 }, (_, index) => ({
        id: `${index}`,
        names: [`client-${index}`],
        networks: [{ network_id: "bridge", name: "bridge" }],
      })),
      networks: [{ id: "bridge", name: "bridge", driver: "bridge" }],
    },
    "Host",
  );
  const nodes = graph.nodes.filter(({ kind }) => kind === "machine");
  expect([nodes[1].at[0] - nodes[0].at[0], nodes[3].at[1] - nodes[0].at[1]]).toEqual([196, 142]);
});

test("dense rows leave room between node details and the next address label", () => {
  const graph = buildTopologyGraph(
    {
      containers: Array.from({ length: 13 }, (_, index) => ({
        id: `${index}`.padStart(2, "0"),
        names: [`client-${`${index}`.padStart(2, "0")}`],
        networks: [{ network_id: "bridge", name: "bridge", ipv4: "172.20.0.2" }],
      })),
      networks: [{ id: "bridge", name: "bridge", driver: "bridge" }],
    },
    "Host",
  );
  const previous = graph.nodes.find(({ id }) => id === "container:03");
  const nextLink = graph.links.find(({ to }) => to === "container:07");
  expect((nextLink?.labelAt?.[1] ?? 0) - (previous?.at[1] ?? 0)).toBeGreaterThanOrEqual(80);
});

test("intended operational and security services have individual segment connections", () => {
  const graph = intendedTopology((key) => key);
  expect(graph.links).toEqual(
    expect.arrayContaining([
      expect.objectContaining({ from: "operational", to: "lite-nas-file-service" }),
      expect.objectContaining({ from: "operational", to: "lite-nas-stream-service" }),
      expect.objectContaining({ from: "operational", to: "lite-nas-sensor-monitor" }),
      expect.objectContaining({ from: "security", to: "lite-nas-security-automation" }),
      expect.objectContaining({ from: "nats", to: "security" }),
    ]),
  );
  const ids = graph.nodes.map(({ id }) => id);
  expect(new Set(ids).size).toBe(ids.length);
});

test("dense host and bridge attachments have distinct branch rows outside neighboring machines", () => {
  const snapshot = {
    containers: [
      ...Array.from({ length: 20 }, (_, index) => ({
        id: `host-${index}`,
        names: [`host-service-${index}`],
        network_mode: "host",
      })),
      {
        id: "bridge-client",
        names: ["bridge-client"],
        networks: [{ network_id: "storage", name: "storage", ipv4: "172.20.0.2" }],
      },
    ],
    networks: [{ id: "storage", name: "storage", driver: "bridge", host_interface: "br-storage" }],
    host_interfaces: [{ name: "br-storage", addresses: ["172.20.0.1/16"] }],
  };
  const graph = buildTopologyGraph(snapshot, "Host");
  const hostLinks = graph.links.filter(
    ({ from, to }) => from === "docker-host" && to.startsWith("container:"),
  );
  expect(new Set(hostLinks.map(({ via }) => via?.at(-1)?.[1])).size).toBe(hostLinks.length);
  const bridgeClient = graph.nodes.find(({ id }) => id === "container:bridge-client");
  const hostMachines = graph.nodes.filter(({ id }) => id.startsWith("container:host-"));
  const rightmostBridgeNode = bridgeClient?.at[0] ?? Number.POSITIVE_INFINITY;
  expect(hostMachines.every(({ at }) => at[0] > rightmostBridgeNode + 160)).toBe(true);
  expect(graph.links.find(({ to }) => to === "storage")?.labelAt?.[0]).toBe(
    graph.nodes.find(({ id }) => id === "storage")?.at[0],
  );
});
