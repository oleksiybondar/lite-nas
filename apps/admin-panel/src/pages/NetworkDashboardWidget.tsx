import { ValueLineChart } from "@components/monitoring/ValueLineChart";
import { formatMetricBytesPerSecond } from "@helpers/metric-display";
import { buildNetworkInterfacePanelItems } from "@helpers/network-metric-panel";
import { useMonitoringPollingSettings } from "@hooks/useMonitoringPollingSettings";
import { useNetworkMetric } from "@hooks/useNetworkMetric";
import { useLanguage } from "@lite-nas/language";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";

/** Renders interface throughput under the network metrics provider. */
export const NetworkDashboardWidget = ({
  networkInterface,
}: {
  networkInterface?: string | undefined;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const { items, isLoading } = useNetworkMetric();
  const { maxRecords } = useMonitoringPollingSettings();
  const interfaces = buildNetworkInterfacePanelItems(items, networkInterface);
  if (interfaces.length === 0 && networkInterface !== undefined && !isLoading) {
    return <Typography>{getLabel("admin.dashboard.networkInterfaceUnavailable")}</Typography>;
  }
  return (
    <Stack spacing={1} sx={{ flex: "1 0 auto" }}>
      {interfaces.map((item) => (
        <Stack key={item.name} spacing={1} sx={{ flex: "1 0 auto" }}>
          {networkInterface === undefined && (
            <Typography variant="subtitle1">{item.name}</Typography>
          )}
          <ValueLineChart
            fillHeight
            capacity={maxRecords}
            formatValue={formatMetricBytesPerSecond}
            stamps={item.throughputSeries.stamps}
            valuesByKey={item.throughputSeries.valuesByKey}
          />
        </Stack>
      ))}
    </Stack>
  );
};
