import { z } from "zod";

/** Validates the live principal returned by Web Gateway. */
const principalSchema = z.object({
  success: z.literal(true),
  data: z.object({ authenticated: z.literal(true), roles: z.array(z.string()) }),
});

/** Sends a same-origin gateway request and refreshes an expired session once. */
export const apiRequest = async (
  path: string,
  method: "GET" | "POST" | "PUT" | "DELETE" = "GET",
  body?: unknown,
): Promise<Response> => {
  const options: RequestInit = { method, credentials: "same-origin" };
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

/** Checks the live browser session before showing host account controls. */
export const canManageUsers = async (): Promise<boolean> => {
  const response = await apiRequest("/api/auth/me");
  if (!response.ok) return false;
  const roles = principalSchema.parse(await response.json()).data.roles;
  return roles.some((role) => role === "admin" || role === "sudo" || role === "lite-nas-security");
};
