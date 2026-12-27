import type { ApiContextValue } from "@dto/api/api";
import { z } from "zod";

const payloadSchema = z.record(z.string(), z.unknown());
const pathSchema = z
  .string()
  .refine(
    (path) =>
      path.startsWith("/api/security/automations/") || path.startsWith("/api/system/automations/"),
  );

/** Sends one validated same-origin Automation request with a single session refresh. */
const request = async (
  path: string,
  method: "GET" | "POST" | "PUT",
  payload?: Record<string, unknown>,
): Promise<Response> => {
  const url = pathSchema.parse(path);
  const options: RequestInit = { method, credentials: "include" };
  if (payload !== undefined) {
    options.headers = { "Content-Type": "application/json" };
    options.body = JSON.stringify(payloadSchema.parse(payload));
  }
  let response = await fetch(url, options);
  if (response.status !== 401) return response;
  const refreshed = await fetch("/api/auth/refresh", { method: "POST", credentials: "include" });
  if (!refreshed.ok) return response;
  response = await fetch(url, options);
  return response;
};

/** Stable API methods keep the automation polling effects from restarting on render. */
const client: ApiContextValue = {
  get: (path) => ({ execute: () => request(path, "GET") }),
  post: (path, payload) => ({ execute: () => request(path, "POST", payload) }),
  put: (path, payload) => ({ execute: () => request(path, "PUT", payload) }),
};

/** Returns the gateway client used by Automation providers. */
export const useApi = (): ApiContextValue => client;
