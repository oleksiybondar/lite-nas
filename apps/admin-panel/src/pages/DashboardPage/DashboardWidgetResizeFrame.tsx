import type { DashboardResizeEdges } from "@helpers/dashboard-layout";
import { useLanguage } from "@lite-nas/language";
import Box from "@mui/material/Box";
import IconButton from "@mui/material/IconButton";
import type { ButtonHTMLAttributes, ReactElement } from "react";

/** Pointer and keyboard handlers attached to a widget control. */
export type DashboardHandleEvents = Pick<
  ButtonHTMLAttributes<HTMLButtonElement>,
  "onPointerDown" | "onPointerMove" | "onLostPointerCapture" | "onKeyDown"
>;

const resizeHandles = [
  { name: "topLeft", edges: [-1, -1], left: "0%", top: "0%", cursor: "nwse-resize" },
  { name: "topRight", edges: [1, -1], left: "100%", top: "0%", cursor: "nesw-resize" },
  { name: "left", edges: [-1, 0], left: "0%", top: "50%", cursor: "ew-resize" },
  { name: "right", edges: [1, 0], left: "100%", top: "50%", cursor: "ew-resize" },
  { name: "bottomLeft", edges: [-1, 1], left: "0%", top: "100%", cursor: "nesw-resize" },
  { name: "bottomRight", edges: [1, 1], left: "100%", top: "100%", cursor: "nwse-resize" },
] as const;

const frameSx = {
  position: "absolute",
  inset: 6,
  border: "1px solid",
  borderColor: "primary.main",
  pointerEvents: "none",
  zIndex: 3,
};

const pointSx = {
  position: "absolute",
  transform: "translate(-50%, -50%)",
  p: 0.75,
  color: "primary.main",
  pointerEvents: "auto",
  touchAction: "none",
  "&::after": {
    content: '""',
    width: 10,
    height: 10,
    bgcolor: "background.paper",
    border: "2px solid currentColor",
    borderRadius: "50%",
  },
};

/** Shows the outline and six independent points of the active resize frame. */
export const DashboardWidgetResizeFrame = ({
  bindHandle,
}: {
  /** Binds a drag or key press to the edges controlled by this point. */
  bindHandle: (edges: DashboardResizeEdges) => DashboardHandleEvents;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Box data-test-class="dashboard-widget-resize-frame" sx={frameSx}>
      {resizeHandles.map(({ name, edges, left, top, cursor }) => (
        <IconButton
          key={name}
          aria-label={getLabel(`admin.dashboard.resizeHandles.${name}`)}
          data-test-class="dashboard-widget-resize-point"
          data-test-name={name}
          sx={{ ...pointSx, left, top, cursor }}
          {...bindHandle(edges)}
        />
      ))}
    </Box>
  );
};
