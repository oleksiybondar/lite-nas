import { z } from "zod";
import { parseUSBDevices, type USBDevice, usbDeviceActionSchema, usbDeviceSchema } from "./schemas";

const principalSchema = z.object({
  success: z.literal(true),
  data: z.object({ authenticated: z.literal(true), roles: z.array(z.string()) }),
});
const actionResponseSchema = z.object({
  success: z.literal(true),
  completed: z.literal(true),
  timestamp: z.string(),
});

/** Sends one same-origin gateway request and retries after a session refresh. */
const apiRequest = async (path: string, options: RequestInit = {}): Promise<Response> => {
  const request = { credentials: "same-origin" as const, ...options };
  let response = await fetch(path, request);
  if (response.status !== 401) return response;
  const refreshed = await fetch("/api/auth/refresh", {
    method: "POST",
    credentials: "same-origin",
  });
  if (!refreshed.ok) return response;
  response = await fetch(path, request);
  return response;
};

/** Checks the live security role accepted by USBGuard gateway routes. */
export const canManageUSBGuard = async (): Promise<boolean> => {
  const response = await apiRequest("/api/auth/me");
  if (!response.ok) return false;
  const roles = principalSchema.parse(await response.json()).data.roles;
  return roles.some((role) => ["lite-nas-security", "admin", "sudo"].includes(role));
};

/** Reads and validates the USBGuard device inventory. */
export const listDevices = async (): Promise<USBDevice[]> => {
  const response = await apiRequest("/api/usbguard/devices");
  if (!response.ok) throw new Error("USBGuard inventory request failed");
  return parseUSBDevices(await response.json());
};

/** Validates one authorization decision before submitting it to the gateway. */
export const setDevicePolicy = async (
  device: USBDevice,
  action: "allow" | "block",
  permanent: boolean,
): Promise<void> => {
  const id = usbDeviceSchema.parse(device).id;
  const payload = usbDeviceActionSchema.parse({ permanent });
  const response = await apiRequest(`/api/usbguard/devices/${encodeURIComponent(id)}/${action}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!response.ok) throw new Error("USBGuard action failed");
  actionResponseSchema.parse(await response.json());
};
