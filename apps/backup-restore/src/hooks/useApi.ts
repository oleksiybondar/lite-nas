import type { ApiContextValue } from "@dto/api/api";
import { z } from "zod";

const payloadSchema = z.record(z.string(), z.unknown());
const pathSchema = z.string().startsWith("/api/backup-restore/");

/** Sends a same-origin Backup and Restore gateway request with session refresh. */
const request = async (
  path: string,
  method: string,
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

/** Exposes the request-action shape consumed by the existing workflow. */
export const useApi = (): ApiContextValue => ({
  get: (path) => ({ execute: () => request(path, "GET") }),
  post: (path, payload) => ({ execute: () => request(path, "POST", payload) }),
  put: (path, payload) => ({ execute: () => request(path, "PUT", payload) }),
  delete: (path) => ({ execute: () => request(path, "DELETE") }),
});
