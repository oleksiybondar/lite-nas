import { z } from "zod";

const serviceUnitNameSchema = z
  .string()
  .min(9)
  .max(256)
  .regex(/^[A-Za-z0-9](?:[A-Za-z0-9_.@:-]|\\x[0-9A-Fa-f]{2})*\.service$/);

/**
 * Runtime schema for one unit in the authenticated system-service inventory.
 */
export const systemServiceInventoryItemSchema = z.object({
  active_state: z.string(),
  description: z.string(),
  enabled_state: z.string().optional(),
  load_state: z.string(),
  name: serviceUnitNameSchema,
  sub_state: z.string(),
});

/**
 * Runtime schema for the system-service inventory response.
 */
export const systemServiceInventoryResponseSchema = z.object({
  data: z.array(systemServiceInventoryItemSchema),
  success: z.literal(true),
  timestamp: z.string(),
});

/**
 * Runtime schema for one persisted Watchdog runtime and recovery policy.
 */
export const watchdogTargetSchema = z.object({
  desired_state: z.enum(["running", "stopped"]),
  expected_enablement: z.string().optional(),
  recover: z.boolean(),
  unit: serviceUnitNameSchema,
});

/**
 * Runtime schema for the persisted Watchdog policy response.
 */
export const watchdogTargetsResponseSchema = z.object({
  data: z.array(watchdogTargetSchema).max(32),
  success: z.literal(true),
  timestamp: z.string(),
});

/**
 * Runtime schema for a complete replacement policy submitted by the admin page.
 */
export const watchdogTargetsUpdateSchema = z.object({
  targets: z.array(watchdogTargetSchema).max(32),
});

export type SystemServiceInventoryItem = z.infer<typeof systemServiceInventoryItemSchema>;
export type WatchdogTarget = z.infer<typeof watchdogTargetSchema>;
