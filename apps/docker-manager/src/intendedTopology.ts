import type { GraphLink, GraphNode, TopologyGraph } from "@lite-nas/network-topology";
import { intendedServices } from "./intendedServices";

type Label = (key: string) => string;

/** Host-networked services with independent listener policies. */
const hostServices: GraphNode[] = [
  {
    id: "postgresql18",
    name: "PostgreSQL",
    detail: "postgresql18",
    kind: "machine",
    at: [480, 95],
  },
] as const;

/** Places the host and core services into the planned network zones. */
function coreNodes(label: Label): GraphNode[] {
  return [
    { id: "host", name: label("docker.topologyHost"), kind: "host", at: [780, 95] },
    { id: "cloudflare", name: "cloudflared", kind: "machine", at: [190, 100] },
    { id: "cloud-bridge", name: "cloudflared-docker", kind: "router", at: [350, 190] },
    { id: "tailscale", name: "tailscaled", kind: "machine", at: [1370, 100] },
    { id: "tail-bridge", name: "tailscale-docker", kind: "router", at: [1170, 190] },
    { id: "nginx", name: "NGINX", detail: "lite-nas-nginx", kind: "machine", at: [565, 235] },
    {
      id: "samba",
      name: "Samba / CIFS",
      detail: "lite-nas-samba · samba-manager",
      kind: "machine",
      at: [780, 235],
    },
    {
      id: "nfs",
      name: "NFS",
      detail: "lite-nas-nfs · nfs-manager",
      kind: "machine",
      at: [995, 235],
    },
    {
      id: "operational",
      name: label("docker.topologyOperationsBridge"),
      kind: "router",
      at: [355, 410],
    },
    {
      id: "security",
      name: label("docker.topologySecurityBridge"),
      kind: "router",
      at: [1205, 410],
    },
    { id: "log-analysis", name: "lite-nas-log-analysis", kind: "machine", at: [1340, 302] },
    { id: "nats", name: "NATS", detail: "lite-nas-nats", kind: "machine", at: [780, 410] },
    { id: "http", name: label("docker.topologyHttpBridge"), kind: "router", at: [615, 467] },
    { id: "models", name: label("docker.topologyModelsBridge"), kind: "router", at: [780, 1390] },
    { id: "monitors", name: label("docker.topologyMonitors"), kind: "interface", at: [195, 460] },
    ...hostServices,
    {
      id: "security-email",
      name: "security-email-notifier",
      detail: "lite-nas-security-email-notifier",
      kind: "machine",
      at: [1205, 470],
    },
    {
      id: "system-email",
      name: "system-email-notifier",
      detail: "lite-nas-system-email-notifier",
      kind: "machine",
      at: [1510, 480],
    },
    {
      id: "email-egress",
      name: label("docker.topologyEmailEgress"),
      kind: "router",
      at: [1590, 555],
    },
    {
      id: "lite-nas-postfix",
      name: "Postfix",
      detail: "lite-nas-postfix",
      kind: "machine",
      at: [1390, 548],
    },
    { id: "internet", name: label("docker.topologyInternet"), kind: "internet", at: [1650, 1710] },
  ];
}

/** Planned links between the host, ingress, core services and egress bridges. */
const intendedLinks: GraphLink[] = [
  { from: "cloudflare", to: "cloud-bridge" },
  { from: "cloud-bridge", to: "nginx", via: [[350, 235]] },
  { from: "tailscale", to: "tail-bridge" },
  { from: "tail-bridge", to: "host", via: [[1170, 95]], label: "SSH" },
  {
    from: "tail-bridge",
    to: "nginx",
    via: [
      [1170, 325],
      [565, 325],
    ],
  },
  {
    from: "tail-bridge",
    to: "samba",
    via: [
      [1170, 325],
      [780, 325],
    ],
  },
  {
    from: "tail-bridge",
    to: "nfs",
    via: [
      [1170, 325],
      [995, 325],
    ],
  },
  ...["nginx", "samba", "nfs", "postgresql18"].map((to) => ({
    from: "host",
    to,
  })),
  ...["operational", "security", "models"].map((to) => ({ from: "nats", to })),
  { from: "nginx", to: "http", label: "HTTP" },
  ...["web-gateway", "moments", "file-service", "stream-service"].map((service) => ({
    from: "http",
    to: `lite-nas-${service}`,
  })),
  {
    from: "operational",
    to: "samba",
    via: [
      [385, 386],
      [710, 386],
      [710, 255],
    ],
  },
  {
    from: "operational",
    to: "nfs",
    via: [
      [385, 386],
      [925, 386],
      [925, 255],
    ],
    label: "NATS",
  },
  { from: "security", to: "log-analysis" },
  { from: "monitors", to: "lite-nas-mount-monitor", kind: "host-resource" },
  { from: "security", to: "security-email" },
  {
    from: "operational",
    to: "system-email",
    via: [
      [355, 362],
      [1620, 362],
      [1620, 480],
    ],
  },
  {
    from: "security-email",
    to: "lite-nas-postfix",
    label: "SMTP",
    via: [
      [1250, 515],
      [1390, 515],
    ],
  },
  {
    from: "system-email",
    to: "lite-nas-postfix",
    label: "SMTP",
    via: [
      [1510, 515],
      [1440, 515],
    ],
  },
  { from: "lite-nas-postfix", to: "email-egress", label: "SMTP" },
  { from: "email-egress", to: "internet", via: [[1650, 555]] },
];

/** Routes host egress and local resource access around the core service links. */
function hostLinks(label: Label): GraphLink[] {
  return [
    {
      from: "host",
      to: "internet",
      via: [
        [730, 45],
        [34, 45],
        [34, 1742],
        [1650, 1742],
      ],
    },
    {
      from: "host",
      to: "log-analysis",
      kind: "host-resource",
      label: label("docker.topologyRsyslogSocket"),
      via: [
        [840, 44],
        [1530, 44],
        [1530, 302],
      ],
    },
    {
      from: "host",
      to: "monitors",
      kind: "host-resource",
      label: label("docker.topologyHostMounts"),
      via: [
        [650, 144],
        [65, 144],
        [65, 460],
      ],
    },
  ];
}

/** Places the three offline model workers on the models segment. */
function addModels(nodes: GraphNode[], links: GraphLink[], label: Label): void {
  const roles = ["Captions", "Translation", "Vectors"];
  roles.forEach((role, index) => {
    const offline = `offline-${index}`;
    const offlineX = 270 + index * 170;
    nodes.push({
      id: offline,
      name: label(`docker.topology${role}`),
      detail: `lite-nas-moments-${["captions", "translate", "vectors"][index]}`,
      kind: "machine",
      at: [offlineX, 1575],
    });
    links.push({ from: "models", to: offline });
  });
}

/** The intended LiteNAS topology from the design, independent of the installed inventory. */
export function intendedTopology(label: Label): TopologyGraph {
  const services = intendedServices();
  const nodes = [...coreNodes(label), ...services.nodes];
  const links = [...intendedLinks, ...hostLinks(label), ...services.links];
  addModels(nodes, links, label);
  return {
    width: 1740,
    height: 1835,
    nodes,
    links,
    captions: [
      { text: label("docker.topologyIngress"), at: [780, 184] },
      { text: label("docker.topologyOfflineModels"), at: [440, 1490] },
      { text: label("docker.topologyRemoteWorkers"), at: [1020, 1490] },
      { text: label("docker.topologyFirewallPolicy"), at: [870, 1780] },
    ],
  };
}
