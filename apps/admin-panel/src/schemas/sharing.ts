import { hostPathSchema } from "@lite-nas/file-browser/schemas";
import { z } from "zod";

/** Validates canonical absolute Unix paths before the host broker resolves them. */
export const shareDirectorySchema = z.string().refine(
  (path) =>
    path.startsWith("/") &&
    !path.includes("\0") &&
    new TextEncoder().encode(path).length <= 4096 &&
    path
      .slice(1)
      .split("/")
      .every((part) => part !== "" && part !== "." && part !== ".."),
);

const permissions = z.object({ path: z.string().max(4096), read_only: z.boolean() });

/** Parses the access policy on an existing SMB share. */
export const smbShareSchema = permissions.extend({
  name: z.string().min(1).max(80),
  guest: z.boolean().default(false),
  users: z.array(z.string().min(1).max(32)).max(128),
});

/** A new SMB share must choose public guest access or an enrolled-user allowlist. */
export const smbShareCreateSchema = smbShareSchema
  .extend({ path: shareDirectorySchema })
  .refine(({ guest, users }) => guest !== users.length > 0);

/** Validates the NFS export policy sent to the NFS manager. */
export const nfsExportSchema = permissions.extend({
  path: shareDirectorySchema,
  pseudo: z.string().min(1).max(4096),
  clients: z.array(z.string().min(1).max(64)).max(128).default([]),
});

/** Validates an existing Unix account and its separate SMB password. */
export const smbEnrollmentSchema = z.object({
  name: z.string().regex(/^[A-Za-z_][A-Za-z0-9_.-]{0,31}$/),
  password: z.string().min(1).max(256),
});

/** Parses the gateway's protocol-specific sharing inventory. */
export const sharingInventorySchema = z.object({
  success: z.literal(true),
  data: z.union([
    z.object({
      roots: z.array(z.string()),
      host_root: hostPathSchema.optional(),
      source_browser: z.boolean().optional(),
      shares: z.array(smbShareSchema),
      users: z.array(z.string()),
    }),
    z.object({
      roots: z.array(z.string()),
      host_root: hostPathSchema.optional(),
      source_browser: z.boolean().optional(),
      exports: z.array(nfsExportSchema),
    }),
  ]),
});
