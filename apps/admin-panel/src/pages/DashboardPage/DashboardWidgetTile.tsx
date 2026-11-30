import { dashboardRowHeight, updateDashboardWidget } from "@helpers/dashboard-layout";
import { useLanguage } from "@lite-nas/language";
import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { DashboardWidgetControls } from "@pages/DashboardPage/DashboardWidgetControls";
import { DashboardWidgetMetric } from "@pages/DashboardPage/DashboardWidgetMetric";
import type { DashboardLayout, DashboardWidget } from "@schemas/profile/dashboard";
import { type Dispatch, type ReactElement, type SetStateAction, useRef } from "react";

const widgetFrameSx = { minWidth: 0, minHeight: 0, p: 0.5, position: "relative" };
const widgetPaperSx = { overflow: "hidden", display: "flex", flexDirection: "column" };
const widgetContentSx = {
  "--monitoring-chart-min-height": "64px",
  flex: 1,
  minHeight: 0,
  overflow: "auto",
  p: 1.5,
};

/** Names the chart or the particular sensor or interface it shows. */
const widgetTitle = (widget: DashboardWidget, getLabel: (key: string) => string): string =>
  widget.networkInterface ??
  widget.sensor?.split(":").at(-1) ??
  getLabel(`admin.dashboard.${widget.kind}`);

/** Renders one tile at its saved grid coordinates or in the narrow-screen stack. */
export const DashboardWidgetTile = ({
  widget,
  gridRows,
  editing,
  setLayout,
}: {
  widget: DashboardWidget;
  /** Number of rows available for resizing. */
  gridRows: number;
  editing: boolean;
  setLayout: Dispatch<SetStateAction<DashboardLayout>>;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const tile = useRef<HTMLDivElement>(null);
  const gridColumn = `${widget.column + 1} / span ${widget.width}`;
  const gridRow = `${widget.row + 1} / span ${widget.height}`;
  return (
    <Box
      ref={tile}
      data-test-class="dashboard-widget"
      data-test-name={widget.kind}
      data-test-interface={widget.networkInterface}
      sx={{
        gridColumn: editing ? gridColumn : { xs: "auto", md: gridColumn },
        gridRow: editing ? gridRow : { xs: "auto", md: gridRow },
        ...widgetFrameSx,
      }}
    >
      <Paper
        sx={{
          ...widgetPaperSx,
          height: editing ? "100%" : { xs: dashboardRowHeight * widget.height, md: "100%" },
        }}
      >
        {editing && (
          <DashboardWidgetControls
            getColumnWidth={() => (tile.current?.getBoundingClientRect().width ?? 0) / widget.width}
            gridRows={gridRows}
            onChange={(next) => setLayout((current) => updateDashboardWidget(current, next))}
            onRemove={() =>
              setLayout((current) => ({
                ...current,
                widgets: current.widgets.filter((item) => item.id !== widget.id),
              }))
            }
            widget={widget}
          />
        )}
        <Stack spacing={1} sx={widgetContentSx}>
          <Typography variant="h2">{widgetTitle(widget, getLabel)}</Typography>
          <DashboardWidgetMetric
            kind={widget.kind}
            networkInterface={widget.networkInterface}
            sensor={widget.sensor}
          />
        </Stack>
      </Paper>
    </Box>
  );
};
