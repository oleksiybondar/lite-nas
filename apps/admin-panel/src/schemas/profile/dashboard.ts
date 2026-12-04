import { z } from "zod";

/** Desktop dashboard dimensions in grid cells. Each old cell spans three by three cells. */
export const dashboardColumns = 18;
export const dashboardMaxRows = 1000;

export const dashboardWidgetKindSchema = z.enum([
  "cpu",
  "cpu-cores",
  "ram",
  "swap",
  "zfs-io",
  "zfs-errors",
  "network",
  "disk",
  "processes",
  "services",
  "sensor",
]);

/** Interface name stored with a network dashboard tile. */
export const dashboardNetworkInterfaceSchema = z.string().min(1).max(256);

const widgetIdentitySchema = z.object({
  id: z.string(),
  kind: dashboardWidgetKindSchema,
  networkInterface: dashboardNetworkInterfaceSchema.optional(),
  sensor: z.string().max(300).optional(),
});

const legacySizeSchema = {
  height: z.union([z.literal(1), z.literal(2)]).default(1),
};
const legacyDashboardSchema = z.discriminatedUnion("version", [
  z.object({
    version: z.literal(1),
    widgets: z
      .array(
        z.object({
          id: z.string(),
          kind: z.enum(["system", "zfs", "cpu", "cpu-cores", "ram", "zfs-io", "zfs-errors"]),
          width: z.union([z.literal(3), z.literal(6), z.literal(12)]),
          ...legacySizeSchema,
        }),
      )
      .max(16),
  }),
  z.object({
    version: z.literal(2),
    widgets: z
      .array(
        widgetIdentitySchema.extend({
          width: z.number().int().min(1).max(6),
          ...legacySizeSchema,
        }),
      )
      .max(16),
  }),
]);

const positionedDashboardSchema = z.object({
  version: z.literal(3),
  rows: z.number().int().min(1).max(dashboardMaxRows),
  widgets: z.array(
    widgetIdentitySchema.extend({
      column: z
        .number()
        .int()
        .min(0)
        .max(dashboardColumns - 1),
      row: z
        .number()
        .int()
        .min(0)
        .max(dashboardMaxRows - 1),
      width: z.number().int().min(1).max(dashboardColumns),
      height: z.number().int().min(1).max(dashboardMaxRows),
    }),
  ),
});

/** Position and span of a saved widget in zero-based desktop grid coordinates. */
export type DashboardWidget = z.infer<typeof positionedDashboardSchema>["widgets"][number];

/** Persisted editable grid, including rows with no widgets. */
export type DashboardLayout = z.infer<typeof positionedDashboardSchema>;

/** Checks bounds and rejects overlap with any other widget. */
export const dashboardWidgetFits = (
  widget: DashboardWidget,
  widgets: DashboardWidget[],
  rows: number,
): boolean => {
  if (widget.column < 0 || widget.row < 0 || widget.width < 1 || widget.height < 1) return false;
  if (widget.column + widget.width > dashboardColumns || widget.row + widget.height > rows)
    return false;
  return !widgets.some((other) => other.id !== widget.id && rectanglesOverlap(widget, other));
};

/** Checks whether two widgets occupy any of the same cells. */
const rectanglesOverlap = (a: DashboardWidget, b: DashboardWidget): boolean =>
  a.column < b.column + b.width &&
  b.column < a.column + a.width &&
  a.row < b.row + b.height &&
  b.row < a.row + a.height;

/** Converts old four- and six-column layouts to positioned cells in visual order. */
const migrateDashboard = ({
  version,
  widgets,
}: z.infer<typeof legacyDashboardSchema>): DashboardLayout => {
  let column = 0;
  let row = 0;
  let rowHeight = 0;
  const positioned = widgets.map((widget) => {
    const width = (version === 1 ? legacyWidth(widget.width) : widget.width) * 3;
    const height = widget.height * 3;
    if (column + width > dashboardColumns) {
      column = 0;
      row += rowHeight;
      rowHeight = 0;
    }
    const positionedWidget = {
      ...widget,
      kind: legacyKind(widget.kind),
      column,
      row,
      width,
      height,
    };
    column += width;
    rowHeight = Math.max(rowHeight, height);
    return positionedWidget;
  });
  return { version: 3, rows: Math.max(3, row + rowHeight), widgets: positioned };
};

/** Maps old widths to the equivalent six-column width before subdividing. */
const legacyWidth = (width: number): number => ({ 3: 2, 6: 3, 12: 6 })[width] ?? 6;

/** Maps retired widget kinds to their replacement charts. */
const legacyKind = (kind: DashboardWidget["kind"] | "system" | "zfs"): DashboardWidget["kind"] => {
  if (kind === "system") return "cpu";
  if (kind === "zfs") return "zfs-io";
  return kind;
};

/** Validates current layouts and upgrades older saved dashboards. */
export const dashboardSchema = z
  .union([positionedDashboardSchema, legacyDashboardSchema.transform(migrateDashboard)])
  .refine(
    ({ widgets, rows }) =>
      new Set(widgets.map(({ id }) => id)).size === widgets.length &&
      widgets.every((widget) => dashboardWidgetFits(widget, widgets, rows)),
    { message: "Dashboard widgets must have unique IDs and fit without overlapping." },
  );
