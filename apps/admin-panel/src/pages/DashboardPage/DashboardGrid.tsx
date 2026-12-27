import { dashboardRowHeight } from "@helpers/dashboard-layout";
import Box from "@mui/material/Box";
import { DashboardWidgetTile } from "@pages/DashboardPage/DashboardWidgetTile";
import { type DashboardLayout, dashboardColumns } from "@schemas/profile/dashboard";
import type { Dispatch, ReactElement, SetStateAction } from "react";

const columns = `repeat(${dashboardColumns}, minmax(0, 1fr))`;
const rowHeight = `${dashboardRowHeight}px`;
const editGridSx = {
  gridTemplateColumns: columns,
  gridAutoRows: rowHeight,
  minWidth: 900,
  backgroundImage:
    "linear-gradient(to right, currentColor 1px, transparent 1px), linear-gradient(to bottom, currentColor 1px, transparent 1px)",
  backgroundSize: `calc(100% / ${dashboardColumns}) ${rowHeight}`,
  color: "divider",
};
const viewGridSx = {
  gridTemplateColumns: { xs: "minmax(0, 1fr)", md: columns },
  gridAutoRows: { xs: "auto", md: rowHeight },
};

/** Shows the freely positioned desktop layout and a stacked view on narrow screens. */
export const DashboardGrid = ({
  layout,
  editing,
  setLayout,
}: {
  layout: DashboardLayout;
  editing: boolean;
  setLayout: Dispatch<SetStateAction<DashboardLayout>>;
}): ReactElement => {
  const widgets = editing
    ? layout.widgets
    : [...layout.widgets].sort((a, b) => a.row - b.row || a.column - b.column);
  return (
    <Box sx={{ overflowX: "auto" }}>
      <Box
        data-testid="dashboard-widget-grid"
        sx={{
          display: "grid",
          ...(editing ? editGridSx : viewGridSx),
          gridTemplateRows: editing ? `repeat(${layout.rows}, ${rowHeight})` : undefined,
        }}
      >
        {widgets.map((widget) => (
          <DashboardWidgetTile
            editing={editing}
            gridRows={layout.rows}
            key={widget.id}
            setLayout={setLayout}
            widget={widget}
          />
        ))}
      </Box>
    </Box>
  );
};
