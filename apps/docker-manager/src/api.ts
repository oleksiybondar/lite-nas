import { z } from "zod";
import {
  dockerContainerIDSchema,
  dockerContainersResponseSchema,
  dockerImageIDSchema,
  dockerImagesResponseSchema,
} from "./schemas";

/** Supported Docker object actions at the browser boundary. */
export type DockerAction = "start" | "stop" | "remove" | "delete-image";

/** Validates the authenticated principal returned by the gateway. */
const principalSchema = z.object({
  success: z.literal(true),
  data: z.object({ authenticated: z.literal(true), roles: z.array(z.string()) }),
});

/** Validates a completed management action. */
const actionResponseSchema = z.object({ success: z.literal(true), completed: z.literal(true) });

/** Sends one same-origin API request, refreshing an expired cookie once. */
export const apiRequest = async (
  path: string,
  method: "GET" | "POST" | "DELETE" = "GET",
): Promise<Response> => {
  const options: RequestInit = { method, credentials: "same-origin" };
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

/** Returns whether the live browser session has host Docker management access. */
export const canManageDocker = async (): Promise<boolean> => {
  const response = await apiRequest("/api/auth/me");
  if (!response.ok) return false;
  const roles = principalSchema.parse(await response.json()).data.roles;
  return roles.includes("sudo") || roles.includes("docker");
};

/** Fetches and validates running/stopped containers and all images. */
export const fetchInventory = async () => {
  const [containers, images] = await Promise.all([
    apiRequest("/api/docker/containers"),
    apiRequest("/api/docker/images"),
  ]);
  if (!containers.ok || !images.ok) throw new Error("Docker inventory request failed");
  return {
    containers: dockerContainersResponseSchema.parse(await containers.json()).data,
    images: dockerImagesResponseSchema.parse(await images.json()).data,
  };
};

/** Validates a full Docker ID before sending one fixed management action. */
export const sendAction = async (kind: DockerAction, id: string): Promise<void> => {
  const path =
    kind === "delete-image"
      ? `/api/docker/images/${encodeURIComponent(dockerImageIDSchema.parse(id))}`
      : `/api/docker/containers/${encodeURIComponent(dockerContainerIDSchema.parse(id))}`;
  const method = kind === "start" || kind === "stop" ? "POST" : "DELETE";
  const response = await apiRequest(method === "POST" ? `${path}/${kind}` : path, method);
  if (!response.ok) throw new Error("Docker action request failed");
  actionResponseSchema.parse(await response.json());
};
