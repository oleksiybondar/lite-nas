import { dashboardRowHeight } from "@helpers/dashboard-layout";
import { useLanguage } from "@lite-nas/language";
import CloseIcon from "@mui/icons-material/Close";
import DragIndicatorIcon from "@mui/icons-material/DragIndicator";
import OpenInFullIcon from "@mui/icons-material/OpenInFull";
import IconButton from "@mui/material/IconButton";
import Stack from "@mui/material/Stack";
import type { DashboardWidget } from "@schemas/profile/dashboard";
import { type PointerEvent, type ReactElement, useRef } from "react";

type GestureMode = "move" | "resize";
type Gesture = {
  mode: GestureMode;
  widget: DashboardWidget;
  x: number;
  y: number;
  columnWidth: number;
  pointerId: number;
};

const keyboardOffsets = new Map([
  ["ArrowLeft", [-1, 0] as const],
  ["ArrowRight", [1, 0] as const],
  ["ArrowUp", [0, -1] as const],
  ["ArrowDown", [0, 1] as const],
]);

/** Converts pointer or keyboard movement into a proposed grid position or size. */
const offsetWidget = (
  widget: DashboardWidget,
  mode: GestureMode,
  x: number,
  y: number,
): DashboardWidget =>
  mode === "move"
    ? { ...widget, column: widget.column + x, row: widget.row + y }
    : { ...widget, width: widget.width + x, height: widget.height + y };

/** Reads the starting position from a handle and captures its pointer until release. */
const startGesture = (
  event: PointerEvent<HTMLButtonElement>,
  mode: GestureMode,
  widget: DashboardWidget,
  columnWidth: number,
): Gesture | null => {
  if (event.button !== 0 || !event.isPrimary || columnWidth <= 0) return null;
  event.currentTarget.setPointerCapture(event.pointerId);
  return {
    mode,
    widget,
    x: event.clientX,
    y: event.clientY,
    columnWidth,
    pointerId: event.pointerId,
  };
};

/** Snaps a captured pointer to whole grid cells relative to the gesture origin. */
const widgetAtPointer = (
  start: Gesture,
  event: PointerEvent<HTMLButtonElement>,
): DashboardWidget => {
  const x = Math.round((event.clientX - start.x) / start.columnWidth);
  const y = Math.round((event.clientY - start.y) / dashboardRowHeight);
  return offsetWidget(start.widget, start.mode, x, y);
};

/** Renders pointer and keyboard handles and a remove action for one editable widget. */
export const DashboardWidgetControls = ({
  widget,
  getColumnWidth,
  onChange,
  onRemove,
}: {
  widget: DashboardWidget;
  getColumnWidth: () => number;
  onChange: (widget: DashboardWidget) => void;
  onRemove: () => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const gesture = useRef<Gesture | null>(null);
  return (
    <Stack direction="row" flexWrap="wrap" sx={{ flexShrink: 0 }}>
      {(["move", "resize"] as const).map((mode) => (
        <IconButton
          key={mode}
          size="small"
          aria-label={getLabel(`admin.dashboard.${mode}`)}
          title={getLabel(`admin.dashboard.${mode}`)}
          data-test-class="dashboard-widget-handle"
          data-test-name={mode}
          sx={{ p: 0.25, touchAction: "none", cursor: mode === "move" ? "move" : "nwse-resize" }}
          onPointerDown={(event) => {
            gesture.current = startGesture(event, mode, widget, getColumnWidth());
          }}
          onPointerMove={(event) => {
            const start = gesture.current;
            if (start?.pointerId !== event.pointerId) return;
            onChange(widgetAtPointer(start, event));
          }}
          onLostPointerCapture={() => {
            gesture.current = null;
          }}
          onKeyDown={(event) => {
            const offset = keyboardOffsets.get(event.key);
            if (!offset) return;
            event.preventDefault();
            onChange(offsetWidget(widget, mode, offset[0], offset[1]));
          }}
        >
          {mode === "move" ? (
            <DragIndicatorIcon fontSize="small" />
          ) : (
            <OpenInFullIcon fontSize="small" />
          )}
        </IconButton>
      ))}
      <IconButton
        size="small"
        sx={{ p: 0.25 }}
        aria-label={getLabel("admin.dashboard.remove")}
        title={getLabel("admin.dashboard.remove")}
        onClick={onRemove}
        data-test-class="dashboard-widget-remove"
      >
        <CloseIcon fontSize="small" />
      </IconButton>
    </Stack>
  );
};
