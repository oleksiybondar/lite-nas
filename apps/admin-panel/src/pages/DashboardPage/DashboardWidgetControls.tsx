import { dashboardRowHeight, resizeDashboardWidget } from "@helpers/dashboard-layout";
import { useLanguage } from "@lite-nas/language";
import CloseIcon from "@mui/icons-material/Close";
import DragIndicatorIcon from "@mui/icons-material/DragIndicator";
import OpenInFullIcon from "@mui/icons-material/OpenInFull";
import Box from "@mui/material/Box";
import IconButton from "@mui/material/IconButton";
import Stack from "@mui/material/Stack";
import type { DashboardHandleEvents } from "@pages/DashboardPage/DashboardWidgetResizeFrame";
import { DashboardWidgetResizeFrame } from "@pages/DashboardPage/DashboardWidgetResizeFrame";
import type { DashboardWidget } from "@schemas/profile/dashboard";
import {
  type KeyboardEvent,
  type PointerEvent,
  type ReactElement,
  type Ref,
  useRef,
  useState,
} from "react";

type WidgetOffset = (widget: DashboardWidget, columns: number, rows: number) => DashboardWidget;

type Gesture = {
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

/** Translates a widget without changing its grid span. */
const moveWidget: WidgetOffset = (widget, columns, rows) => ({
  ...widget,
  column: widget.column + columns,
  row: widget.row + rows,
});

/** Captures a primary pointer and measures the current grid at the start of the drag. */
const startGesture = (
  event: PointerEvent<HTMLButtonElement>,
  widget: DashboardWidget,
  columnWidth: number,
): Gesture | null => {
  if (event.button !== 0 || !event.isPrimary || columnWidth <= 0) return null;
  event.currentTarget.setPointerCapture(event.pointerId);
  return { widget, x: event.clientX, y: event.clientY, columnWidth, pointerId: event.pointerId };
};

/** Binds grid-snapped pointer and keyboard input to a move or resize handle. */
const useWidgetHandle = (
  widget: DashboardWidget,
  getColumnWidth: () => number,
  onChange: (widget: DashboardWidget) => void,
) => {
  const gesture = useRef<Gesture | null>(null);

  return (offsetWidget: WidgetOffset): DashboardHandleEvents => ({
    onPointerDown: (event: PointerEvent<HTMLButtonElement>) => {
      gesture.current = startGesture(event, widget, getColumnWidth());
    },
    onPointerMove: (event: PointerEvent<HTMLButtonElement>) => {
      const start = gesture.current;
      if (start?.pointerId !== event.pointerId) return;

      const columns = Math.round((event.clientX - start.x) / start.columnWidth);
      const rows = Math.round((event.clientY - start.y) / dashboardRowHeight);
      onChange(offsetWidget(start.widget, columns, rows));
    },
    onLostPointerCapture: () => {
      gesture.current = null;
    },
    onKeyDown: (event: KeyboardEvent<HTMLButtonElement>) => {
      const offset = keyboardOffsets.get(event.key);
      if (!offset) return;
      event.preventDefault();
      const [columns, rows] = offset;
      onChange(offsetWidget(widget, columns, rows));
    },
  });
};

/** Renders editing actions and a toggleable six-handle resize frame for one widget. */
export const DashboardWidgetControls = ({
  widget,
  gridRows,
  getColumnWidth,
  onChange,
  onRemove,
}: {
  widget: DashboardWidget;
  /** The bottom bound of the editable grid in rows. */
  gridRows: number;
  getColumnWidth: () => number;
  onChange: (widget: DashboardWidget) => void;
  onRemove: () => void;
}): ReactElement => {
  const [resizing, setResizing] = useState(false);
  const resizeButton = useRef<HTMLButtonElement>(null);
  const bindHandle = useWidgetHandle(widget, getColumnWidth, onChange);
  return (
    <Box
      sx={{ display: "contents" }}
      onKeyDown={(event) => {
        if (event.key !== "Escape" || !resizing) return;
        event.stopPropagation();
        setResizing(false);
        resizeButton.current?.focus();
      }}
    >
      <DashboardWidgetToolbar
        moveHandle={bindHandle(moveWidget)}
        onRemove={onRemove}
        onToggleResize={() => setResizing(!resizing)}
        resizeButton={resizeButton}
        resizing={resizing}
      />
      {resizing && (
        <DashboardWidgetResizeFrame
          bindHandle={(edges) =>
            bindHandle((current, columns, rows) =>
              resizeDashboardWidget(current, edges, { columns, rows }, gridRows),
            )
          }
        />
      )}
    </Box>
  );
};

/** Shows the widget's editing actions and reflects whether the resize frame is open. */
const DashboardWidgetToolbar = ({
  moveHandle,
  onRemove,
  onToggleResize,
  resizeButton,
  resizing,
}: {
  moveHandle: DashboardHandleEvents;
  onRemove: () => void;
  onToggleResize: () => void;
  resizeButton: Ref<HTMLButtonElement>;
  resizing: boolean;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const resizeLabel = getLabel("admin.dashboard.resize");
  return (
    <Stack direction="row" flexWrap="wrap" sx={{ flexShrink: 0 }}>
      <IconButton
        size="small"
        aria-label={getLabel("admin.dashboard.move")}
        title={getLabel("admin.dashboard.move")}
        data-test-class="dashboard-widget-handle"
        data-test-name="move"
        sx={{ p: 0.25, touchAction: "none", cursor: "move" }}
        {...moveHandle}
      >
        <DragIndicatorIcon fontSize="small" />
      </IconButton>
      <IconButton
        ref={resizeButton}
        size="small"
        aria-label={resizeLabel}
        aria-pressed={resizing}
        color={resizing ? "primary" : "default"}
        title={resizeLabel}
        data-test-class="dashboard-widget-handle"
        data-test-name="resize"
        sx={{ p: 0.25 }}
        onClick={onToggleResize}
      >
        <OpenInFullIcon fontSize="small" />
      </IconButton>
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
