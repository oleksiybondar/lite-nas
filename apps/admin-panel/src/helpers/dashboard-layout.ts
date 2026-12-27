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

/** Identifies the edges moved by a resize handle, with zero on the untouched axis. */
export type DashboardResizeEdges = readonly [horizontal: -1 | 1, vertical: -1 | 0 | 1];

/** Moves the selected edges within grid bounds and keeps the opposite edges anchored. */
export const resizeDashboardWidget = (
  widget: DashboardWidget,
  [horizontal, vertical]: DashboardResizeEdges,
  { columns, rows }: { columns: number; rows: number },
  gridRows: number,
): DashboardWidget => {
  const right = widget.column + widget.width;
  const bottom = widget.row + widget.height;
  const column =
    horizontal < 0 ? Math.max(0, Math.min(right - 1, widget.column + columns)) : widget.column;
  const row = vertical < 0 ? Math.max(0, Math.min(bottom - 1, widget.row + rows)) : widget.row;
  const nextRight =
    horizontal > 0 ? Math.max(column + 1, Math.min(dashboardColumns, right + columns)) : right;
  const nextBottom = vertical > 0 ? Math.max(row + 1, Math.min(gridRows, bottom + rows)) : bottom;
  return { ...widget, column, row, width: nextRight - column, height: nextBottom - row };
};

/** Height of one small desktop grid row in pixels. */
export const dashboardRowHeight = 80;
