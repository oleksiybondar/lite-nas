import { z } from "zod";

/** Inventory views accepted from the standalone app's URL. */
export const dockerViewSchema = z.enum(["containers", "images"]);

/** Validated inventory view selected by the app URL. */
export type DockerView = z.infer<typeof dockerViewSchema>;

/** Full Docker container IDs accepted at the browser request boundary. */
export const dockerContainerIDSchema = z.string().regex(/^[a-f0-9]{64}$/);

/** Full sha256 image IDs accepted at the browser request boundary. */
export const dockerImageIDSchema = z.string().regex(/^sha256:[a-f0-9]{64}$/);

/** Docker container inventory returned by the gateway. */
export const dockerContainersResponseSchema = z.object({
  success: z.literal(true),
  data: z.array(
    z.object({
      id: dockerContainerIDSchema,
      names: z.array(z.string()),
      image: z.string(),
      image_id: dockerImageIDSchema,
      state: z.string(),
      status: z.string(),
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
      is_lite_nas: z.boolean(),
    }),
  ),
});

/** Container item validated before rendering or reuse in an action. */
export type DockerContainer = z.infer<typeof dockerContainersResponseSchema>["data"][number];

/** Image item validated before rendering or reuse in an action. */
export type DockerImage = z.infer<typeof dockerImagesResponseSchema>["data"][number];
