import { monitoringPollingSettingsSchema } from "@schemas/monitoring/monitoring-polling-settings";
import { sensorChartsSchema, sensorMarkersSchema } from "@schemas/monitoring/sensor";
import { dashboardSchema } from "@schemas/profile/dashboard";
import { z } from "zod";

/** Runtime contract for the admin panel's own `.lite-nas/admin-panel.json`. */
export const adminSettingsSchema = z.object({
  dashboard: dashboardSchema.optional(),
  sensorMarkers: sensorMarkersSchema.optional(),
  sensorCharts: sensorChartsSchema.optional(),
  theme: z.object({
    mode: z.enum(["light", "dark"]),
    source: z.enum(["default", "os", "user"]),
    templateName: z.literal("default"),
  }),
  monitoring: z.record(z.string(), monitoringPollingSettingsSchema),
});
