import { PercentGradientChart } from "@components/monitoring/PercentGradientChart";
import { PercentGradientMultiChart } from "@components/monitoring/PercentGradientMultiChart";
import {
  toSystemPerCoreCpuChartSeries,
  toSystemRamChartSeries,
  toSystemSwapChartSeries,
  toSystemTotalCpuChartSeries,
} from "@helpers/system-metric-chart";
import { useMonitoringPollingSettings } from "@hooks/useMonitoringPollingSettings";
import { useSystemMetric } from "@hooks/useSystemMetric";
import { useLanguage } from "@lite-nas/language";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";

const chartSeriesByKind = {
  cpu: toSystemTotalCpuChartSeries,
  ram: toSystemRamChartSeries,
  swap: toSystemSwapChartSeries,
};

/** Renders one system chart under its matching metrics provider. */
export const SystemDashboardWidget = ({
  kind,
}: {
  kind: "cpu-cores" | keyof typeof chartSeriesByKind;
}): ReactElement => {
  const { items } = useSystemMetric();
  const { maxRecords } = useMonitoringPollingSettings();
  const { getLabel } = useLanguage();
  const snapshots = items.filter((item) => item.CPU && item.Mem);
  if (kind === "cpu-cores") {
    const series = toSystemPerCoreCpuChartSeries(snapshots);
    return (
      <PercentGradientMultiChart
        fillHeight
        capacity={maxRecords}
        stamps={series.stamps}
        valuesByKey={series.valuesByKey}
      />
    );
  }
  const series = chartSeriesByKind[kind](snapshots);
  if (kind === "swap" && series.values.length === 0) {
    return (
      <Typography color="text.secondary" data-testid="percent-gradient-chart-empty" variant="body2">
        {getLabel("admin.dashboard.noData")}
      </Typography>
    );
  }
  return (
    <PercentGradientChart
      fillHeight
      capacity={maxRecords}
      stamps={series.stamps}
      values={series.values}
    />
  );
};
