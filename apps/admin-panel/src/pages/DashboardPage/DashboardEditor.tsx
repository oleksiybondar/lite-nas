import { createDashboardWidget, placeDashboardWidget } from "@helpers/dashboard-layout";
import { useNetworkMetric } from "@hooks/useNetworkMetric";
import { useLanguage } from "@lite-nas/language";
import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import {
  type DashboardLayout,
  type DashboardWidget,
  dashboardMaxRows,
  dashboardNetworkInterfaceSchema,
} from "@schemas/profile/dashboard";
import type { Dispatch, ReactElement, SetStateAction } from "react";

const widgetKinds = [
  "cpu",
  "cpu-cores",
  "ram",
  "swap",
  "zfs-io",
  "zfs-errors",
  "disk",
  "processes",
  "services",
] as const;

/** Lists the fixed widgets and one option for each valid interface in the latest snapshot. */
const buildWidgetOptions = (interfaces: { name: string }[]) => {
  const options: Pick<DashboardWidget, "kind" | "networkInterface">[] = widgetKinds.map((kind) => ({
    kind,
  }));
  for (const { name } of interfaces) {
    if (dashboardNetworkInterfaceSchema.safeParse(name).success) {
      options.push({ kind: "network", networkInterface: name });
    }
  }
  return options;
};

/** Displays the dashboard's tile picker and save feedback while editing. */
export const DashboardEditor = ({
  layout,
  setLayout,
  save,
  saved,
  saveFailed,
}: {
  layout: DashboardLayout;
  setLayout: Dispatch<SetStateAction<DashboardLayout>>;
  save: () => Promise<void>;
  saved: boolean;
  saveFailed: boolean;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const { items } = useNetworkMetric();
  const options = buildWidgetOptions(items.at(-1)?.interfaces ?? []);
  return (
    <Paper sx={{ p: 2 }}>
      <Stack spacing={1}>
        <Typography variant="h2">{getLabel("admin.dashboard.widgets")}</Typography>
        <Typography variant="body2">{getLabel("admin.dashboard.gridInstructions")}</Typography>
        <Stack direction="row" flexWrap="wrap" gap={1}>
          <Button
            data-testid="dashboard-add-row"
            disabled={layout.rows >= dashboardMaxRows}
            onClick={() =>
              setLayout((current) => ({
                ...current,
                rows: Math.min(dashboardMaxRows, current.rows + 1),
              }))
            }
          >
            {getLabel("admin.dashboard.addRow")}
          </Button>
          {options.map(({ kind, networkInterface }) => {
            const canAdd = (current: DashboardLayout): boolean =>
              !current.widgets.some(
                (widget) => widget.kind === kind && widget.networkInterface === networkInterface,
              );
            const label = getLabel(`admin.dashboard.${kind}`);
            return (
              <Button
                data-test-class="dashboard-add-widget"
                data-test-name={kind}
                data-test-interface={networkInterface}
                disabled={!canAdd(layout)}
                key={`${kind}:${networkInterface ?? ""}`}
                onClick={() =>
                  setLayout((current) =>
                    canAdd(current)
                      ? placeDashboardWidget(current, createDashboardWidget(kind, networkInterface))
                      : current,
                  )
                }
              >
                {networkInterface === undefined ? label : `${label}: ${networkInterface}`}
              </Button>
            );
          })}
          <Button data-testid="dashboard-save-button" onClick={() => void save()}>
            {getLabel("admin.dashboard.save")}
          </Button>
          {saved && <Typography role="status">{getLabel("admin.dashboard.saved")}</Typography>}
          {saveFailed && (
            <Typography color="error" role="alert">
              {getLabel("admin.dashboard.saveFailed")}
            </Typography>
          )}
        </Stack>
      </Stack>
    </Paper>
  );
};
