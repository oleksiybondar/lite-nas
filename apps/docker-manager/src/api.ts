import { z } from "zod";
import type {
  DockerContainer,
  DockerCreatePayload,
  DockerHostInterface,
  DockerImage,
  DockerNetwork,
} from "./schemas";
import {
  dockerContainerIDSchema,
  dockerContainersResponseSchema,
  dockerCreatePayloadSchema,
  dockerImageIDSchema,
  dockerImagesResponseSchema,
  dockerNetworksResponseSchema,
} from "./schemas";

/** Supported Docker object actions at the browser boundary. */
export type DockerAction = "start" | "stop" | "remove" | "delete-image";

/** Inventory categories that can be pruned independently. */
export type DockerPruneKind = "containers" | "images" | "networks";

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

/** Returns whether the live browser session has host Docker management access. */
export const canManageDocker = async (): Promise<boolean> => {
  const response = await apiRequest("/api/auth/me");
  if (!response.ok) return false;
  const roles = principalSchema.parse(await response.json()).data.roles;
  return roles.includes("sudo") || roles.includes("docker");
};

/** Fetches and validates running and stopped containers. */
export const fetchContainers = async (): Promise<DockerContainer[]> => {
  const containers = await apiRequest("/api/docker/containers");
  if (!containers.ok) throw new Error(`/api/docker/containers: HTTP ${containers.status}`);
  return dockerContainersResponseSchema.parse(await containers.json()).data;
};

/** Fetches and validates all Docker images. */
export const fetchImages = async (): Promise<DockerImage[]> => {
  const images = await apiRequest("/api/docker/images");
  if (!images.ok) throw new Error(`/api/docker/images: HTTP ${images.status}`);
  return dockerImagesResponseSchema.parse(await images.json()).data;
};

/** Fetches and validates the Docker network inventory. */
export const fetchNetworks = async (): Promise<{
  data: DockerNetwork[];
  host_interfaces?: DockerHostInterface[];
}> => {
  const response = await apiRequest("/api/docker/networks");
  if (!response.ok) throw new Error(`/api/docker/networks: HTTP ${response.status}`);
  return dockerNetworksResponseSchema.parse(await response.json());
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

/** Requests one fixed Docker cleanup operation. */
export const pruneDocker = async (kind: DockerPruneKind): Promise<void> => {
  const response = await apiRequest(`/api/docker/${kind}/prune`, "POST");
  if (!response.ok) throw new Error(`Docker ${kind} cleanup failed`);
  actionResponseSchema.parse(await response.json());
};

/** Validates user-selected settings and creates a running container. */
export const createContainer = async (value: DockerCreatePayload): Promise<void> => {
  const payload = dockerCreatePayloadSchema.parse(value);
  const response = await apiRequest("/api/docker/containers", "POST", payload);
  if (!response.ok) throw new Error(`Docker container creation failed: HTTP ${response.status}`);
  actionResponseSchema.parse(await response.json());
};
