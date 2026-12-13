import type { GraphLink, GraphNode } from "@lite-nas/network-topology";

const operational = [
  "auth",
  "backup-restore",
  "disk-metrics",
  "docker-manager",
  "file-service",
  "firewall-manager",
  "journal-manager",
  "moments",
  "moments-media-processor",
  "mount-monitor",
  "network-manager",
  "network-metrics",
  "operational-safety-automation",
  "process-metrics",
  "resources-monitor",
  "sensor-monitor",
  "service-metrics",
  "service-watchdog",
  "services-manager",
  "session-manager",
  "stream-service",
  "system-logging-manager",
  "system-metrics",
  "system-service-monitor",
  "usb-manager",
  "users-manager",
  "web-gateway",
  "zfs-manager",
  "zfs-metrics",
];

const security = [
  "antivirus",
  "antivirus-updater",
  "integrity",
  "network-security",
  "rbac",
  "security-automation",
  "security-logging-manager",
];

/** Draws one machine per deployment and routes it around other containers in the segment. */
function placeServices(services: string[], segment: string, trunk: number, columns: number[]) {
  const nodes: GraphNode[] = [];
  const links: GraphLink[] = [];
  services.forEach((service, index) => {
    const id = `lite-nas-${service}`;
    const x = columns[index % columns.length];
    const y = 610 + Math.floor(index / columns.length) * 102;
    const branch = y - 28 - (index % columns.length) * 5;
    nodes.push({ id, name: service, kind: "machine", at: [x, y], detail: id });
    links.push({
      from: segment,
      to: id,
      via: [
        [trunk, branch],
        [x, branch],
      ],
    });
  });
  return { nodes, links };
}

/** The planned NATS clients that do not need a dedicated placement in the ingress or AI zones. */
export function intendedServices() {
  const operations = placeServices(operational, "operational", 355, [100, 265, 460, 635]);
  const defenses = placeServices(security, "security", 1205, [1040, 1360, 1530]);
  return {
    nodes: [...operations.nodes, ...defenses.nodes],
    links: [...operations.links, ...defenses.links],
  };
}
