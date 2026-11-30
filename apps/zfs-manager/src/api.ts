import { z } from "zod";
import {
  type CreatePayload,
  createSchema,
  deleteSchema,
  inventorySchema,
  setSchema,
  type ZFSItem,
} from "./schemas";

/** Sends a same-origin authenticated request and refreshes an expired cookie once. */
const request = async (path: string, body?: unknown): Promise<Response> => {
  const options: RequestInit = {
    method: body === undefined ? "GET" : "POST",
    credentials: "same-origin",
  };
  if (body !== undefined) {
    options.headers = { "Content-Type": "application/json" };
    options.body = JSON.stringify(body);
  }
  let response = await fetch(path, options);
  if (response.status !== 401) return response;
  const refreshed = await fetch("/api/auth/refresh", {
    method: "POST",
    credentials: "same-origin",
  });
  if (!refreshed.ok) return response;
  response = await fetch(path, options);
  return response;
};

/** Checks a live administrator or sudo session before loading the embedded UI. */
export const canManageZFS = async (): Promise<boolean> => {
  const response = await request("/api/auth/me");
  if (!response.ok) return false;
  const principal = z
    .object({ success: z.literal(true), data: z.object({ roles: z.array(z.string()) }) })
    .parse(await response.json());
  return principal.data.roles.some((role) => ["admin", "sudo"].includes(role.trim().toLowerCase()));
};

/** Loads and validates the full ZFS inventory. */
export const listItems = async (): Promise<ZFSItem[]> => {
  const response = await request("/api/zfs/items");
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  return inventorySchema.parse(await response.json()).data;
};

/** Creates one validated ZFS object. */
export const createItem = async (payload: CreatePayload): Promise<void> => {
  const response = await request("/api/zfs/items", createSchema.parse(payload));
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  z.object({ success: z.literal(true), completed: z.literal(true) }).parse(await response.json());
};

/** Destroys one validated object without recursion. */
export const deleteItem = async (kind: ZFSItem["kind"], name: string): Promise<void> => {
  const response = await request("/api/zfs/delete", deleteSchema.parse({ kind, name }));
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  z.object({ success: z.literal(true), completed: z.literal(true) }).parse(await response.json());
};

/** Changes one validated property. */
export const setProperty = async (
  kind: "pool" | "dataset" | "volume",
  name: string,
  property: string,
  value: string,
): Promise<void> => {
  const response = await request("/api/zfs/set", setSchema.parse({ kind, name, property, value }));
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  z.object({ success: z.literal(true), completed: z.literal(true) }).parse(await response.json());
};
