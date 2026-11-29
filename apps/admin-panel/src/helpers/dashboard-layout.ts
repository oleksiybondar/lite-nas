import {
  type DashboardLayout,
  type DashboardWidget,
  dashboardColumns,
  dashboardMaxRows,
  dashboardWidgetFits,
} from "@schemas/profile/dashboard";

/** Adds a tile to the first free space, extending the grid when necessary. */
export const placeDashboardWidget = (
  layout: DashboardLayout,
  widget: DashboardWidget,
): DashboardLayout => {
  const position = findFreePosition(layout, widget);
  if (!position) return layout;
  const placed = { ...widget, ...position };
  return {
    ...layout,
    rows: Math.max(layout.rows, placed.row + placed.height),
    widgets: [...layout.widgets, placed],
  };
};

/** Finds space up to the first row below all placed widgets. */
const findFreePosition = (layout: DashboardLayout, widget: DashboardWidget) => {
  const maxRow = Math.min(
    dashboardMaxRows - widget.height,
    layout.widgets.reduce((bottom, item) => Math.max(bottom, item.row + item.height), 0),
  );
  const columns = dashboardColumns - widget.width + 1;
  for (let cell = 0; cell < (maxRow + 1) * columns; cell++) {
    const position = { row: Math.floor(cell / columns), column: cell % columns };
    if (dashboardWidgetFits({ ...widget, ...position }, layout.widgets, dashboardMaxRows)) {
      return position;
    }
  }
  return undefined;
};

/** Creates a tile with the same footprint as a default tile in the old layout. */
export const createDashboardWidget = (
  kind: DashboardWidget["kind"],
  networkInterface?: string,
): DashboardWidget => ({
  id: crypto.randomUUID(),
  kind,
  networkInterface,
  column: 0,
  row: 0,
  width: 9,
  height: 3,
});

/** Moves or resizes a tile only when its proposed position is still available. */
export const updateDashboardWidget = (
  layout: DashboardLayout,
  widget: DashboardWidget,
): DashboardLayout => {
  if (!dashboardWidgetFits(widget, layout.widgets, layout.rows)) return layout;
  return {
    ...layout,
    widgets: layout.widgets.map((item) => (item.id === widget.id ? widget : item)),
  };
};

/** Height of one small desktop grid row in pixels. */
export const dashboardRowHeight = 80;
