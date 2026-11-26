import { hostPathSchema } from "@lite-nas/file-browser";
import { z } from "zod";

const principalSchema = z.object({
  success: z.literal(true),
  data: z.object({ authenticated: z.literal(true), roles: z.array(z.string()) }),
});

/** Sends a same-origin gateway request and retries once after a session refresh. */
export const apiRequest = async (
  path: string,
  method: "GET" | "POST" | "DELETE" = "GET",
  body?: unknown,
): Promise<Response> => {
  const options: RequestInit = { method, credentials: "same-origin" };
  if (body !== undefined) {
    options.headers = { "Content-Type": "application/json" };
    options.body = JSON.stringify(z.object({ folder: hostPathSchema }).parse(body));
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

/** Checks the live host roles used by the security task gateway routes. */
export const canManageSecurity = async (): Promise<boolean> => {
  const response = await apiRequest("/api/auth/me");
  if (!response.ok) return false;
  const roles = principalSchema.parse(await response.json()).data.roles;
  return roles.some((role) => ["lite-nas-security", "admin", "sudo"].includes(role));
};

/** Request action used by the existing task flow. */
type RequestAction = { execute: () => Promise<Response> };

/** GET method contract consumed by task pages. */
export type SecurityGet = (path: string) => RequestAction;

/** POST method contract consumed by task pages. */
export type SecurityPost = (path: string, body?: unknown) => RequestAction;

/** DELETE method contract consumed by task pages. */
export type SecurityDelete = (path: string) => RequestAction;

/** Builds one validated task read. */
export const get: SecurityGet = (path) => ({ execute: () => apiRequest(path) });

/** Builds one validated task mutation. */
export const post: SecurityPost = (path, body) => ({
  execute: () => apiRequest(path, "POST", body),
});

/** Builds one validated task deletion request. */
export const del: SecurityDelete = (path) => ({
  execute: () => apiRequest(path, "DELETE"),
});
