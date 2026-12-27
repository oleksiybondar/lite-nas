import { PercentGradientChart } from "@components/monitoring/PercentGradientChart";
import type { SystemMetricSnapshotDTO } from "@dto/monitoring/system-metric";
import { formatMetricBytes } from "@helpers/metric-display";
import type { MetricChartSeries } from "@helpers/system-metric-chart";
import { useLanguage } from "@lite-nas/language";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";

/** Displays swap capacity and history for either all swap or just active zram devices. */
export const SystemMetricsCardSwapChart = ({
  capacity,
  kind,
  sample,
  series,
}: {
  capacity: number;
  kind: "swap" | "zram";
  sample: SystemMetricSnapshotDTO["Zram"];
  series: MetricChartSeries;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const label = getLabel(`admin.dashboard.${kind}`);
  const details =
    sample &&
    ([
      ["total", sample.TotalBytes],
      ["used", sample.UsedBytes],
      ["available", Math.max(0, sample.TotalBytes - sample.UsedBytes)],
      ["ramUsed", sample.RamUsedBytes],
    ] as const);

  return (
    <Paper
      aria-label={label}
      component="section"
      data-testid={`system-metrics-${kind}-group`}
      sx={{ flex: 1, minWidth: 0, p: 1 }}
      variant="outlined"
    >
      <Stack spacing={0.625}>
        <Typography data-testid={`system-metrics-${kind}-chart-title`} variant="body2">
          {label}
        </Typography>
        {details && (
          <Stack direction="row" flexWrap="wrap" gap={1.5} useFlexGap>
            {details.map(([key, value]) =>
              value === undefined ? null : (
                <Typography
                  data-test-class={`system-metrics-${kind}-detail`}
                  data-test-name={key}
                  key={key}
                  variant="body2"
                >
                  {getLabel(`admin.dashboard.swapDetails.${key}`)}: {formatMetricBytes(value)}
                </Typography>
              ),
            )}
          </Stack>
        )}
        {series.values.length > 0 ? (
          <PercentGradientChart capacity={capacity} stamps={series.stamps} values={series.values} />
        ) : (
          <Typography color="text.secondary" variant="body2">
            {getLabel("admin.dashboard.noData")}
          </Typography>
        )}
      </Stack>
    </Paper>
  );
};
