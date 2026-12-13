import {
  topologyAttachmentSchema,
  topologyContainerSchema,
  topologyHostInterfaceSchema,
  topologyNetworkSchema,
} from "@lite-nas/network-topology";
import { z } from "zod";

/** Inventory views accepted from the standalone app's URL. */
export const dockerViewSchema = z.enum(["containers", "images", "networks", "topology"]);

/** Validated inventory view selected by the app URL. */
export type DockerView = z.infer<typeof dockerViewSchema>;

/** Full Docker container IDs accepted at the browser request boundary. */
export const dockerContainerIDSchema = z.string().regex(/^[a-f0-9]{64}$/);

/** Full sha256 image IDs accepted at the browser request boundary. */
export const dockerImageIDSchema = z.string().regex(/^sha256:[a-f0-9]{64}$/);

/** Validated per-container or aggregated per-image endpoint. */
const dockerAttachmentSchema = topologyAttachmentSchema.extend({
  network_id: z.string(),
  name: z.string(),
});
export type DockerNetworkAttachment = z.infer<typeof dockerAttachmentSchema>;

/** Docker container inventory returned by the gateway. */
export const dockerContainersResponseSchema = z.object({
  success: z.literal(true),
  data: z.array(
    topologyContainerSchema.extend({
      id: dockerContainerIDSchema,
      image: z.string(),
      image_id: dockerImageIDSchema,
      state: z.string(),
      status: z.string(),
      networks: z.array(dockerAttachmentSchema).optional(),
      usage: z
        .object({
          cpu_percent: z.number().nonnegative().optional(),
          ram_bytes: z.number().int().nonnegative().optional(),
          swap_bytes: z.number().int().nonnegative().optional(),
        })
        .optional(),
      is_lite_nas: z.boolean(),
    }),
  ),
});

/** All-images inventory returned by the gateway. */
export const dockerImagesResponseSchema = z.object({
  success: z.literal(true),
  data: z.array(
    z.object({
      id: dockerImageIDSchema,
      repo_tags: z.array(z.string()).nullable(),
      size: z.number().nonnegative(),
      in_use: z.boolean(),
      networks: z.array(dockerAttachmentSchema).optional(),
      is_lite_nas: z.boolean(),
    }),
  ),
});

/** Host link validated before rendering in the topology. */
export type DockerHostInterface = z.infer<typeof topologyHostInterfaceSchema>;

/** Network inventory returned by the gateway. */
export const dockerNetworksResponseSchema = z.object({
  success: z.literal(true),
  host_interfaces: z.array(topologyHostInterfaceSchema.extend({ name: z.string() })).optional(),
  data: z.array(
    topologyNetworkSchema.extend({
      name: z.string(),
      scope: z.string(),
      subnets: z.array(z.string()),
      gateways: z.array(z.string()).optional(),
      internal: z.boolean(),
      is_lite_nas: z.boolean(),
    }),
  ),
});

/** Network item validated before rendering. */
export type DockerNetwork = z.infer<typeof dockerNetworksResponseSchema>["data"][number];

/** Container item validated before rendering or reuse in an action. */
export type DockerContainer = z.infer<typeof dockerContainersResponseSchema>["data"][number];

/** Image item validated before rendering or reuse in an action. */
export type DockerImage = z.infer<typeof dockerImagesResponseSchema>["data"][number];

/** Validates run settings before they are sent to the gateway. */
export const dockerCreatePayloadSchema = z.object({
  image: z
    .string()
    .min(1)
    .max(255)
    .regex(/^[a-zA-Z0-9][a-zA-Z0-9._:/@-]*$/)
    .refine((value) => !value.includes("..")),
  name: z
    .string()
    .max(128)
    .regex(/^$|^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/),
  command: z.array(z.string().min(1).max(1024)).max(32),
  environment: z
    .array(
      z
        .string()
        .regex(/^[a-zA-Z_][a-zA-Z0-9_]*=[^\r\n]*$/)
        .max(4096),
    )
    .max(64),
  ports: z
    .array(
      z.object({
        host: z.number().int().min(1).max(65535),
        container: z.number().int().min(1).max(65535),
        protocol: z.enum(["tcp", "udp"]),
      }),
    )
    .max(32),
  mounts: z
    .array(
      z.object({
        source: z
          .string()
          .min(1)
          .max(255)
          .refine(
            (value) =>
              !value.includes("..") &&
              (value.startsWith("/") || /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/.test(value)),
          ),
        target: z
          .string()
          .startsWith("/")
          .max(255)
          .refine((value) => !value.includes("..")),
        read_only: z.boolean(),
      }),
    )
    .max(32),
  restart_policy: z.enum(["no", "always", "unless-stopped", "on-failure"]),
  interactive: z.boolean(),
});

/** Browser payload for one new detached container. */
export type DockerCreatePayload = z.infer<typeof dockerCreatePayloadSchema>;
