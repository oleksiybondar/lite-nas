import { z } from "zod";

/** Supported ZFS inventory views. */
export const viewSchema = z.enum(["pools", "datasets", "volumes", "snapshots"]);
export type ZFSView = z.infer<typeof viewSchema>;

/** Browser-facing ZFS object with all four category fields. */
export const itemSchema = z.object({
  name: z.string(),
  kind: z.enum(["pool", "dataset", "volume", "snapshot"]),
  used: z.string(),
  available: z.string(),
  referenced: z.string(),
  mountpoint: z.string(),
  volsize: z.string(),
  health: z.string(),
  size: z.string().default(""),
  devices: z.array(z.string()).default([]),
  properties: z.record(z.string(), z.string()).default({}),
});
export type ZFSItem = z.infer<typeof itemSchema>;

/** Gateway inventory response. */
export const inventorySchema = z.object({ success: z.literal(true), data: z.array(itemSchema) });

/** Valid host ZFS object name and option-safe operand. */
const poolName = /^[A-Za-z][A-Za-z0-9_.-]*$/;
const componentName = /^[A-Za-z0-9_][A-Za-z0-9_.:-]*$/;
export const validName = (kind: ZFSItem["kind"], name: string): boolean => {
  if (!validNameText(name)) return false;
  if (kind === "snapshot") return validSnapshotName(name);
  const parts = name.split("/");
  return validPathParts(parts) && (kind === "pool" ? parts.length === 1 : parts.length >= 2);
};

/** Rejects malformed or option-shaped ZFS operands before path parsing. */
const validNameText = (name: string): boolean =>
  name.length > 0 && name.length <= 255 && !name.includes("..") && !name.includes("//");

/** Checks the pool and child components of one ZFS path. */
const validPathParts = (parts: string[]): boolean =>
  poolName.test(parts[0]) && parts.slice(1).every((part) => componentName.test(part));

/** Accepts a root dataset name or a nested dataset or volume path for a snapshot. */
export const validSnapshotSource = (name: string): boolean =>
  validName("pool", name) || validName("dataset", name);

/** Checks a snapshot operand and its source path. */
const validSnapshotName = (name: string): boolean => {
  const parts = name.split("@");
  return parts.length === 2 && componentName.test(parts[1]) && validSnapshotSource(parts[0]);
};

/** Checks pool layout against the number and uniqueness of selected devices. */
const validPoolLayout = (data: {
  devices?: string[];
  layout?: "single" | "mirror" | "raidz";
}): boolean => {
  const count = data.devices?.length ?? 0;
  if (new Set(data.devices).size !== count) return false;
  if (data.layout === "single") return count === 1;
  if (data.layout === "mirror") return count >= 2;
  return data.layout === "raidz" && count >= 3;
};

/** Runtime schema for creation payloads sent by the API layer. */
export const createSchema = z
  .object({
    kind: itemSchema.shape.kind,
    name: z.string(),
    layout: z.enum(["single", "mirror", "raidz"]).optional(),
    devices: z
      .array(
        z
          .string()
          .regex(/^\/dev\/[A-Za-z0-9_./:+-]+$/)
          .refine((path) => !path.includes("..") && !path.includes("//") && !path.endsWith("/")),
      )
      .max(16)
      .optional(),
    size: z
      .string()
      .regex(/^[1-9][0-9]*[KMGTP]$/)
      .optional(),
    recursive: z.boolean().optional(),
  })
  .refine((data) => validName(data.kind, data.name))
  .refine((data) => data.kind !== "pool" || validPoolLayout(data))
  .refine((data) => data.kind !== "volume" || data.size !== undefined);
export type CreatePayload = z.infer<typeof createSchema>;

/** Runtime schema for non-recursive deletion. */
export const deleteSchema = z
  .object({ kind: itemSchema.shape.kind, name: z.string() })
  .refine((data) => validName(data.kind, data.name));

/** Editable property values supported by the service. */
export const propertyOptions: Record<"pool" | "dataset" | "volume", Record<string, string[]>> = {
  pool: { autoreplace: ["on", "off"], autoexpand: ["on", "off"] },
  dataset: {
    compression: ["off", "lz4", "zstd", "gzip"],
    atime: ["on", "off"],
    readonly: ["on", "off"],
    quota: [],
    mountpoint: [],
  },
  volume: { compression: ["off", "lz4", "zstd", "gzip"], readonly: ["on", "off"], volsize: [] },
};

/** Runtime schema for supported property changes. */
export const setSchema = z
  .object({
    kind: z.enum(["pool", "dataset", "volume"]),
    name: z.string(),
    property: z.string(),
    value: z.string(),
  })
  .refine(
    (data) =>
      validName(data.kind, data.name) && Object.hasOwn(propertyOptions[data.kind], data.property),
  )
  .refine((data) => {
    const choices = propertyOptions[data.kind][data.property];
    if (choices.length) return choices.includes(data.value);
    if (data.property === "mountpoint")
      return (
        data.value.startsWith("/mnt/") && !data.value.includes("..") && !/[\r\n\t]/.test(data.value)
      );
    return /^[1-9][0-9]*[KMGTP]$/.test(data.value);
  });
