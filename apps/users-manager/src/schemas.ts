import { z } from "zod";

/** Accepts local host account and group names supported by the backend. */
const hostNameSchema = z.string().regex(/^[A-Za-z_][A-Za-z0-9_.-]{0,31}$/);
export const accountNameSchema = hostNameSchema.refine((name) => name !== "root");

/** Enforces the host's minimum length and required password character classes. */
const passwordValueSchema = z
  .string()
  .min(9)
  .max(4096)
  .regex(/\p{Lu}/u)
  .regex(/\p{Ll}/u)
  .regex(/\p{Nd}/u)
  .regex(/[^\p{L}\p{N}]/u);

/** Validates the account inventory returned by the gateway. */
export const accountsInventorySchema = z.object({
  success: z.literal(true),
  data: z.object({
    users: z.array(
      z.object({
        name: z.string(),
        uid: z.number().int().nonnegative(),
        gid: z.number().int().nonnegative(),
        full_name: z.string(),
        home: z.string(),
        shell: z.string(),
        primary_group: z.string(),
        groups: z.array(z.string()),
        system: z.boolean(),
      }),
    ),
    groups: z.array(
      z.object({
        name: z.string(),
        gid: z.number().int().nonnegative(),
        members: z.array(z.string()),
      }),
    ),
  }),
});

/** Validates the regular account preset and initial password before transport. */
export const accountCreateSchema = z.object({
  name: accountNameSchema,
  full_name: z
    .string()
    .max(128)
    .regex(/^[^:\r\n]*$/),
  preset: z.enum(["user", "admin", "security"]),
  password: passwordValueSchema,
});

/** Validates a replacement supplementary group list before transport. */
export const accountGroupsSchema = z.object({
  groups: z.array(hostNameSchema).max(128),
});

/** Mirrors the host password policy before transport; host PAM remains authoritative. */
export const accountPasswordSchema = z.object({
  password: passwordValueSchema,
});

/** One local host user returned by the account API. */
export type AccountUser = z.infer<typeof accountsInventorySchema>["data"]["users"][number];

/** One local host group returned by the account API. */
export type AccountGroup = z.infer<typeof accountsInventorySchema>["data"]["groups"][number];

/** Parses one supported standalone account inventory route. */
export const viewSchema = z.enum(["overview", "users", "system-users", "groups"]);
