import type {
  TopologyContainer,
  TopologyHostInterface,
  TopologyNetwork,
  TopologySnapshot,
} from "./schemas";
import { containerName, groupSegments, type Segment } from "./topologyLayout";

/** A point on the diagram, in SVG units. */
export type Point = readonly [number, number];

/** One machine, network, or external endpoint on the canvas. */
export type GraphNode = {
  id: string;
  name: string;
  kind: "host" | "router" | "machine" | "interface" | "internet";
  at: Point;
  detail?: string;
  /** Docker inventory provenance, when this node represents an observed container. */
  origin?: "lite-nas" | "third-party" | "unknown";
};

/** A connection with optional waypoints, interface addresses, and network identity. */
export type GraphLink = {
  from: string;
  to: string;
  via?: Point[];
  label?: string;
  labelAt?: Point;
  kind?: "host-resource";
  network?: string;
};

/** A complete topology drawing shared by the browser and both exports. */
export type TopologyGraph = {
  width: number;
  height: number;
  nodes: GraphNode[];
  links: GraphLink[];
  captions?: { text: string; at: Point }[];
};

/** Keeps operational and security networks at opposite edges of the live canvas. */
function segmentOrder(name: string): number {
  if (name.includes("operational")) return -1;
  if (name.includes("security")) return 1;
  return 0;
}

type Endpoint = { network: string; addresses: string[] };
type Workload = { container: TopologyContainer; endpoints: Endpoint[] };
type Lane = { id: string; columns: number; left: number; width: number };

const columnWidth = 196;
const rowHeight = 142;

/** Reserves separate horizontal space for each namespace, its trunk and its machines. */
function makeLanes(ids: string[], workloads: Workload[]): Lane[] {
  let left = 32;
  return ids.map((id) => {
    const count = workloads.filter(
      ({ endpoints }) => endpoints.length < 2 && (endpoints[0]?.network ?? "") === id,
    ).length;
    const columns = Math.min(4, Math.max(1, Math.ceil(Math.sqrt(count))));
    const width = columns * columnWidth + 28;
    const lane = { id, columns, left, width };
    left += width;
    return lane;
  });
}

/** Builds one container node, retaining its original name and Docker state. */
function machine(container: TopologyContainer, x: number, y: number): GraphNode {
  let origin: GraphNode["origin"] = "unknown";
  if (container.is_lite_nas !== undefined) {
    origin = container.is_lite_nas ? "lite-nas" : "third-party";
  }
  return {
    id: `container:${container.id}`,
    name: containerName(container),
    kind: "machine",
    at: [x, y],
    detail: container.state,
    origin,
  };
}

/** Starts host-namespace branches after the uplink header has cleared. */
function laneEntry(source: GraphNode, trunk: number, top: number): Point[] {
  return source.kind === "host"
    ? [
        [source.at[0], top - 92],
        [trunk, top - 92],
      ]
    : [[trunk, source.at[1] + 52]];
}

/** Keeps single-network branches inside their lane and puts IPs beside their endpoint. */
function placeLane(lane: Lane, workloads: Workload[], top: number, source?: GraphNode) {
  const members = workloads.filter(
    ({ endpoints }) => endpoints.length < 2 && (endpoints[0]?.network ?? "") === lane.id,
  );
  const links: GraphLink[] = [];
  const nodes = members.map(({ container, endpoints }, index) => {
    const column = index % lane.columns;
    const x = lane.left + (columnWidth + 28) / 2 + column * columnWidth;
    const y = top + Math.floor(index / lane.columns) * rowHeight;
    const node = machine(container, x, y);
    const branch = y - 33 - column * 7;
    if (source)
      links.push({
        from: source.id,
        to: node.id,
        via: [...laneEntry(source, lane.left + 25, top), [lane.left + 25, branch], [x, branch]],
        label: endpoints[0]?.addresses.join(" · "),
        labelAt: [x, branch - 5],
      });
    return node;
  });
  return { nodes, links };
}

/** Places multi-network containers between their outermost networks in a separate routing band. */
function placeShared(workloads: Workload[], byId: Map<string, GraphNode>, top: number) {
  const links: GraphLink[] = [];
  const nodes = workloads
    .filter(({ endpoints }) => endpoints.length > 1)
    .map(({ container, endpoints }, row) => {
      const positions = endpoints.flatMap(({ network }) => byId.get(network)?.at[0] ?? []);
      const x = (Math.min(...positions) + Math.max(...positions)) / 2;
      const y = top + row * rowHeight;
      const node = machine(container, x, y);
      endpoints.forEach(({ network, addresses }, index) => {
        const source = byId.get(network);
        if (!source) return;
        const branch = y - 35 - index * 12;
        links.push({
          from: network,
          to: node.id,
          via: [
            [source.at[0], branch],
            [x + (index - (endpoints.length - 1) / 2) * 28, branch],
          ],
          label: addresses.join(" · "),
          labelAt: [(source.at[0] + x) / 2, branch - 4],
        });
      });
      return node;
    });
  return { nodes, links };
}

/** Returns the observed parent-interface link or address-bearing bridge connection. */
function liveUplink({ id, driver }: TopologyNetwork, source: TopologyHostInterface): GraphLink[] {
  switch (driver) {
    case "macvlan":
    case "ipvlan":
      return [{ from: `interface:${source.name}`, to: id }];
    case "bridge":
      return source.addresses?.length
        ? [{ from: "docker-host", to: id, label: source.addresses.join(" · ") }]
        : [];
    default:
      return [];
  }
}

/** Matches Docker driver options with interfaces reported by the host. */
function liveUplinks(
  networks: TopologyNetwork[],
  interfaces: TopologyHostInterface[],
): GraphLink[] {
  return networks.flatMap((network) => {
    const source = interfaces.find((link) => link.name === network.host_interface);
    return source ? liveUplink(network, source) : [];
  });
}

/** Uses the real host in place of Docker's built-in host network and ignores none. */
function connectionId(segment: Segment): string | undefined {
  const driver = segment?.network?.driver ?? segment.name;
  if (driver === "host") return "docker-host";
  if (driver === "none" || driver === "null") return undefined;
  return segment.id;
}

/** Indexes reported memberships while keeping each container represented once. */
function getWorkloads(containers: TopologyContainer[], segments: Segment[]): Workload[] {
  const byContainer = new Map<string, Endpoint[]>();
  segments.forEach((segment) => {
    const network = connectionId(segment);
    if (!network) return;
    segment.members.forEach(({ container, addresses }) => {
      const endpoints = byContainer.get(container.id) ?? [];
      endpoints.push({ network, addresses });
      byContainer.set(container.id, endpoints);
    });
  });
  return [...containers]
    .sort((a, b) => containerName(a).localeCompare(containerName(b)))
    .map((container) => ({
      container,
      endpoints: byContainer.get(container.id) ?? [],
    }));
}

/** Staggers uplink tracks in the header and labels addresses by their destination. */
function routeUplink(link: GraphLink, nodes: Map<string, GraphNode>, index: number): GraphLink {
  const from = nodes.get(link.from);
  const to = nodes.get(link.to);
  if (!from || !to) return link;
  const track = 100 + index * 18;
  return {
    ...link,
    via: [
      [from.at[0], track],
      [to.at[0], track],
    ],
    labelAt: [to.at[0], to.at[1] - 33],
  };
}

/** Details a bridge as reported by Docker. */
function bridgeDetail(segment: Segment | undefined): string {
  return [segment?.network?.driver, ...(segment?.network?.subnets ?? [])]
    .filter(Boolean)
    .join(" · ");
}

/** Creates an inventory header node for a lane with an observed endpoint. */
function rootNode(
  lane: Lane,
  name: string | undefined,
  kind: GraphNode["kind"],
  y: number,
): GraphNode[] {
  return name ? [{ id: lane.id, name, kind, at: [lane.left + lane.width / 2, y] }] : [];
}

/** Places the namespace root, Docker bridges and physical ports along the header. */
function placeRoots(
  lanes: Lane[],
  {
    segments,
    ports,
    host,
    routerY,
  }: {
    segments: Segment[];
    ports: TopologyHostInterface[];
    host: string;
    routerY: number;
  },
): GraphNode[] {
  const definitions = new Map(segments.map((segment) => [segment.id, segment]));
  const interfaces = new Map(ports.map((port) => [`interface:${port.name}`, port]));
  return lanes.flatMap((lane) => {
    const port = interfaces.get(lane.id);
    const segment = definitions.get(lane.id);
    if (lane.id === "docker-host") return rootNode(lane, host, "host", 45);
    if (port)
      return rootNode(lane, port.name, "interface", routerY).map((node) => ({
        ...node,
        detail: port.addresses?.join(" · "),
      }));
    return rootNode(lane, segment?.name, "router", routerY).map((node) => ({
      ...node,
      detail: bridgeDetail(segment),
    }));
  });
}

/** Looks up physical ports and the bridge or host they are attached to. */
function physicalLinks(networks: TopologyNetwork[], ports: TopologyHostInterface[]): GraphLink[] {
  return ports.map(({ name, master }) => ({
    from: `interface:${name}`,
    to:
      networks.find(({ host_interface }) => master && host_interface === master)?.id ??
      "docker-host",
  }));
}

/** Associates each observed link with the network at either end, or the host namespace. */
function assignNetworks(links: GraphLink[], routers: Segment[]): GraphLink[] {
  const networkIds = new Set(routers.map(({ id }) => id));
  return links.map((link) => ({
    ...link,
    network: [link.from, link.to].find((id) => networkIds.has(id)) ?? "docker-host",
  }));
}

/** Builds the observed topology using Docker memberships and reported Linux links. */
export function buildTopologyGraph(
  { containers, networks, host_interfaces: interfaces = [], host_name }: TopologySnapshot,
  fallbackHost: string,
): TopologyGraph {
  const { segments } = groupSegments(containers, networks);
  const workloads = getWorkloads(containers, segments);
  const routers = segments.filter((segment) => connectionId(segment) === segment.id);
  routers.sort((a, b) => segmentOrder(a.name) - segmentOrder(b.name));
  const bridgeNames = new Set(
    networks
      .filter(({ driver }) => driver === "bridge")
      .map(({ host_interface }) => host_interface),
  );
  const ports = interfaces.filter(({ name }) => !bridgeNames.has(name));
  const physical = physicalLinks(networks, ports);
  const uplinks = [...physical, ...liveUplinks(networks, interfaces)];
  const ids = routers.map(({ id }) => id);
  ids.splice(Math.ceil(ids.length / 2), 0, "docker-host");
  const detached = workloads.some(({ endpoints }) => !endpoints.length) ? [""] : [];
  const lanes = makeLanes([...ids, ...physical.map(({ from }) => from), ...detached], workloads);
  const routerY = 148 + uplinks.length * 18;
  const roots = placeRoots(lanes, {
    segments: routers,
    ports,
    host: host_name ?? fallbackHost,
    routerY,
  });
  const byId = new Map(roots.map((node) => [node.id, node]));
  const shared = placeShared(workloads, byId, routerY + 160);
  const top = (shared.nodes.at(-1)?.at[1] ?? routerY) + 148;
  const placements = lanes.map((lane) => placeLane(lane, workloads, top, byId.get(lane.id)));
  const nodes = [...roots, ...shared.nodes, ...placements.flatMap((lane) => lane.nodes)];
  const last = lanes.at(-1);
  return {
    width: (last ? last.left + last.width : 0) + 32,
    height: Math.max(routerY + 84, ...nodes.map(({ at }) => at[1] + 84)),
    nodes,
    links: assignNetworks(
      [
        ...uplinks.map((edge, index) => routeUplink(edge, byId, index)),
        ...shared.links,
        ...placements.flatMap((lane) => lane.links),
      ],
      routers,
    ),
  };
}
