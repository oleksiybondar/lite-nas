import { DiskMetricProvider } from "@providers/DiskMetricProvider";
import { MonitoringPollingSettingsProvider } from "@providers/MonitoringPollingSettingsProvider";
import { ProcessMetricProvider } from "@providers/ProcessMetricProvider";
import { SensorMetricProvider } from "@providers/SensorMetricProvider";
import { ServiceMetricProvider } from "@providers/ServiceMetricProvider";
import { SystemMetricProvider } from "@providers/SystemMetricProvider";
import { ZFSMetricProvider } from "@providers/ZFSMetricProvider";
import type { DashboardWidget } from "@schemas/profile/dashboard";
import type { ComponentType, PropsWithChildren, ReactElement } from "react";

type WidgetKind = DashboardWidget["kind"];
type MetricSource =
  | "system-metrics"
  | "zfs-metrics"
  | "disk-metrics"
  | "process-metrics"
  | "service-metrics"
  | "sensor-monitor";

const sourceByKind: Record<Exclude<WidgetKind, "network">, MetricSource> = {
  cpu: "system-metrics",
  "cpu-cores": "system-metrics",
  ram: "system-metrics",
  swap: "system-metrics",
  "zfs-io": "zfs-metrics",
  "zfs-errors": "zfs-metrics",
  disk: "disk-metrics",
  processes: "process-metrics",
  services: "service-metrics",
  sensor: "sensor-monitor",
};

const providerBySource: Record<MetricSource, ComponentType<PropsWithChildren>> = {
  "system-metrics": SystemMetricProvider,
  "zfs-metrics": ZFSMetricProvider,
  "disk-metrics": DiskMetricProvider,
  "process-metrics": ProcessMetricProvider,
  "service-metrics": ServiceMetricProvider,
  "sensor-monitor": SensorMetricProvider,
};

/** Mounts the existing source context and polling settings around a dashboard tile with its own metric source. */
export const DashboardMetricProvider = ({
  children,
  kind,
}: PropsWithChildren<{ kind: Exclude<WidgetKind, "network"> }>): ReactElement => {
  const source = sourceByKind[kind];
  const Provider = providerBySource[source];
  return (
    <MonitoringPollingSettingsProvider storageKey={source}>
      <Provider>{children}</Provider>
    </MonitoringPollingSettingsProvider>
  );
};
