import type { TopologyAttachment, TopologyContainer, TopologyNetwork } from "./schemas";

/** An endpoint in a segment, including the container that owns or shares it. */
export type Member = { container: TopologyContainer; addresses: string[] };

/** A lane groups all container endpoints attached to the same Docker network. */
export type Segment = { id: string; name: string; network?: TopologyNetwork; members: Member[] };

/** Returns the display name for a Docker container, with an ID fallback. */
export const containerName = (container: TopologyContainer): string =>
  container.names.map((name) => name.replace(/^\//, "")).join(", ") || container.id.slice(0, 12);

/** Follows Docker's explicit network-namespace references without looping on stale inventory. */
function networkOwner(
  container: TopologyContainer,
  containers: Map<string, TopologyContainer>,
  visited = new Set<string>(),
): TopologyContainer {
  if (container.networks?.length || visited.has(container.id)) return container;
  const mode = container.network_mode;
  if (!mode?.startsWith("container:")) return container;
  const owner = containers.get(mode.slice(10));
  if (!owner) return container;
  visited.add(container.id);
  return networkOwner(owner, containers, visited);
}

/** Preserves host and none mode even when the daemon supplies no separate endpoint. */
function containerAttachments(container: TopologyContainer): TopologyAttachment[] {
  if (container.networks?.length) return container.networks;
  const mode = container.network_mode;
  if (mode === "host" || mode === "none") return [{ network_id: "", name: mode }];
  return [];
}

/** Records a reported endpoint, including attachments to networks missing from this snapshot. */
function addMember(
  segments: Map<string, Segment>,
  networks: Map<string, TopologyNetwork>,
  container: TopologyContainer,
  attachment: TopologyAttachment,
): void {
  const id =
    attachment.network_id || networks.get(attachment.name)?.id || `name:${attachment.name}`;
  const segment = segments.get(id) ?? { id, name: attachment.name, members: [] };
  const addresses = [attachment.ipv4, attachment.ipv6].filter((ip): ip is string => Boolean(ip));
  segment.members.push({ container, addresses });
  segments.set(id, segment);
}

/** Groups endpoints by Docker network and orders busier segments first. */
export function groupSegments(containers: TopologyContainer[], networks: TopologyNetwork[]) {
  const segments = new Map<string, Segment>(
    networks.map((network) => [
      network.id,
      { id: network.id, name: network.name, network, members: [] },
    ]),
  );
  const networksByName = new Map(networks.map((network) => [network.name, network]));
  const containersByReference = new Map<string, TopologyContainer>(
    containers.flatMap((container) =>
      [container.id, ...container.names.map((name) => name.replace(/^\//, ""))].map((name) => [
        name,
        container,
      ]),
    ),
  );
  const unattached: Member[] = [];
  for (const container of [...containers].sort((a, b) =>
    containerName(a).localeCompare(containerName(b)),
  )) {
    const attachments = containerAttachments(networkOwner(container, containersByReference));
    if (!attachments.length) unattached.push({ container, addresses: [] });
    attachments.forEach((attachment) => {
      addMember(segments, networksByName, container, attachment);
    });
  }
  return {
    segments: [...segments.values()].sort(
      (a, b) =>
        b.members.length - a.members.length ||
        a.name.localeCompare(b.name) ||
        a.id.localeCompare(b.id),
    ),
    unattached,
  };
}
