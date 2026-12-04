import { z } from "zod";

export type View = "routes" | "firewall";
export type Operation = { kind: "add" | "delete"; fields: Record<string, string | number> };

const route = z.object({
  destination: z.string(),
  gateway: z.string().optional(),
  device: z.string().optional(),
  metric: z.number().int().nonnegative().optional(),
});

const rule = z.object({
  action: z.enum(["allow", "deny", "reject"]),
  source: z.string().optional(),
  port: z.number().int().min(1).max(65535),
  protocol: z.enum(["tcp", "udp"]),
});

const entry = z.object({
  label: z.string(),
  detail: z.string().optional(),
  route: route.optional(),
  rule: rule.optional(),
});

const snapshot = z.object({
  completed: z.literal(true),
  output: z.string().optional(),
  entries: z.array(entry).optional(),
  firewall_status: z.enum(["active", "inactive"]).optional(),
});

export type InventoryEntry = z.infer<typeof entry>;
export type InventorySnapshot = z.infer<typeof snapshot>;

const reply = z.object({ success: z.literal(true), data: snapshot });

const paths: Record<View, string> = {
  routes: "/api/networking/routes",
  firewall: "/api/firewall/rules",
};

/** Sends an inventory or mutation request and checks the gateway response. */
export async function managementRequest(view: View, operation?: Operation, signal?: AbortSignal) {
  const options: RequestInit = { credentials: "same-origin", signal };
  if (operation) {
    options.method = "POST";
    options.headers = { "Content-Type": "application/json" };
    options.body = JSON.stringify({
      kind: operation.kind,
      [view === "routes" ? "route" : "rule"]: operation.fields,
    });
  }
  const response = await authenticatedRequest(paths[view], options);
  if (!response.ok) throw new Error("Management request failed");
  return reply.parse(await response.json()).data;
}

/** Refreshes an expired LiteNAS session and retries the original request once. */
async function authenticatedRequest(path: string, options: RequestInit) {
  const response = await fetch(path, options);
  if (response.status !== 401) return response;
  const refresh = await fetch("/api/auth/refresh", {
    method: "POST",
    credentials: "same-origin",
    signal: options.signal,
  });
  return refresh.ok ? fetch(path, options) : response;
}
