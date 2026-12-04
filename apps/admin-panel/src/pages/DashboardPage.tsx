import { createDashboardWidget, placeDashboardWidget } from "@helpers/dashboard-layout";
import { collectAdminSettings } from "@helpers/profile-settings";
import { useApi } from "@hooks/useApi";
import Stack from "@mui/material/Stack";
import { DashboardEditor } from "@pages/DashboardPage/DashboardEditor";
import { DashboardGrid } from "@pages/DashboardPage/DashboardGrid";
import { DashboardHeader } from "@pages/DashboardPage/DashboardHeader";
import { MonitoringPollingSettingsProvider } from "@providers/MonitoringPollingSettingsProvider";
import { NetworkMetricProvider } from "@providers/NetworkMetricProvider";
import { adminSettingsSchema } from "@schemas/profile/admin-settings";
import {
  type DashboardLayout,
  type DashboardWidget,
  dashboardNetworkInterfaceSchema,
  dashboardSchema,
  dashboardWidgetKindSchema,
} from "@schemas/profile/dashboard";
import { type ReactElement, useEffect, useState } from "react";

const defaults = dashboardSchema.parse({
  version: 2,
  widgets: [
    { id: "cpu", kind: "cpu", width: 3, height: 1 },
    { id: "ram", kind: "ram", width: 3, height: 1 },
    { id: "swap", kind: "swap", width: 3, height: 1 },
    { id: "zfs-io", kind: "zfs-io", width: 3, height: 1 },
    { id: "zfs-errors", kind: "zfs-errors", width: 3, height: 1 },
  ],
});

/** Keeps one tile per metric, sensor, or network interface in saved layouts. */
const uniqueWidgets = (widgets: DashboardWidget[]): DashboardWidget[] =>
  widgets.filter(
    (widget, index) =>
      widgets.findIndex(
        (candidate) =>
          candidate.kind === widget.kind &&
          candidate.sensor === widget.sensor &&
          candidate.networkInterface === widget.networkInterface,
      ) === index,
  );

/** Validates a sensor identifier supplied by telemetry navigation. */
const requestedSensor = (sensor: string | null): string | null => {
  if (!sensor || !/^(temperatures|voltages|clocks|fans|throttling):.{1,256}$/.test(sensor))
    return null;
  return sensor;
};

/** Parses the tile kind and its optional target from a telemetry link. */
const readRequestedWidget = (
  kind: DashboardWidget["kind"],
  params: URLSearchParams,
): DashboardWidget | undefined => {
  const widget = createDashboardWidget(kind);
  switch (kind) {
    case "sensor": {
      const sensor = requestedSensor(params.get("sensor"));
      return sensor === null ? undefined : { ...widget, sensor };
    }
    case "network": {
      const networkInterface = dashboardNetworkInterfaceSchema.safeParse(params.get("interface"));
      return networkInterface.success
        ? { ...widget, networkInterface: networkInterface.data }
        : undefined;
    }
    default:
      return widget;
  }
};

/** Applies a validated add request from telemetry navigation to the loaded layout. */
const addRequestedWidget = (
  current: DashboardLayout,
  setEditing: (editing: boolean) => void,
): DashboardLayout => {
  const params = new URLSearchParams(window.location.search);
  const requested = dashboardWidgetKindSchema.safeParse(params.get("add"));
  if (!requested.success) return current;

  const widget = readRequestedWidget(requested.data, params);
  if (!widget) return current;

  const unique = uniqueWidgets([...current.widgets, widget]);
  if (unique.length === current.widgets.length) return current;
  const next = placeDashboardWidget(current, widget);
  if (next === current) return current;
  window.history.replaceState(window.history.state, "", window.location.pathname);
  setEditing(true);
  return next;
};

/** Reads the saved dashboard, falling back to defaults for missing or invalid profiles. */
const readDashboard = async (get: ReturnType<typeof useApi>["get"]): Promise<DashboardLayout> => {
  const response = await get("/f/profile/admin-panel").execute();
  if (!response.ok) return defaults;
  const parsed = adminSettingsSchema.safeParse(await response.json());
  if (!parsed.success || !parsed.data.dashboard) return defaults;
  window.localStorage.setItem(
    "lite-nas.admin-panel.dashboard",
    JSON.stringify(parsed.data.dashboard),
  );
  return { ...parsed.data.dashboard, widgets: uniqueWidgets(parsed.data.dashboard.widgets) };
};

/** Saves the dashboard while preserving the rest of the current profile document. */
const persistDashboard = async (
  get: ReturnType<typeof useApi>["get"],
  put: ReturnType<typeof useApi>["put"],
  layout: DashboardLayout,
): Promise<void> => {
  const dashboard = dashboardSchema.parse(layout);
  const response = await get("/f/profile/admin-panel").execute();
  const current = response.ok ? adminSettingsSchema.safeParse(await response.json()) : null;
  if (current && !current.success) throw new Error("Invalid profile document");
  const document = adminSettingsSchema.parse({
    ...(current?.success ? current.data : collectAdminSettings()),
    dashboard,
  });
  const saved = await put("/f/profile/admin-panel", { document }).execute();
  if (!saved.ok) throw new Error("Profile save failed");
  window.localStorage.setItem("lite-nas.admin-panel.dashboard", JSON.stringify(dashboard));
};

/** Downloads the validated dashboard layout as JSON. */
const downloadDashboard = (layout: DashboardLayout): void => {
  const blob = new Blob([JSON.stringify(dashboardSchema.parse(layout), null, 2)], {
    type: "application/json",
  });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = "dashboard.json";
  anchor.click();
  URL.revokeObjectURL(url);
};

/** Loads the saved layout and applies any tile request from telemetry navigation. */
const useLoadedDashboard = (
  get: ReturnType<typeof useApi>["get"],
  setLayout: (layout: DashboardLayout) => void,
  setEditing: (editing: boolean) => void,
): void => {
  useEffect(() => {
    let active = true;
    void readDashboard(get)
      .then((loaded) => {
        if (active) setLayout(addRequestedWidget(loaded, setEditing));
      })
      .catch(() => {
        if (active) setLayout(addRequestedWidget(defaults, setEditing));
      });
    return () => {
      active = false;
    };
  }, [get, setEditing, setLayout]);
};

/** Saves the current layout and tracks the result shown in the dashboard editor. */
const useDashboardSave = (
  get: ReturnType<typeof useApi>["get"],
  put: ReturnType<typeof useApi>["put"],
  layout: DashboardLayout,
) => {
  const [saved, setSaved] = useState(false);
  const [saveFailed, setSaveFailed] = useState(false);
  const save = async (): Promise<void> => {
    try {
      await persistDashboard(get, put, layout);
      setSaved(true);
      setSaveFailed(false);
    } catch {
      setSaved(false);
      setSaveFailed(true);
    }
  };
  return { save, saved, saveFailed, setSaved };
};

/** Renders a positioned telemetry dashboard and persists its JSON profile. */
export const DashboardPage = (): ReactElement => {
  const { get, put } = useApi();
  const [layout, setLayout] = useState(defaults);
  const [editing, setEditing] = useState(false);
  const { save, saved, saveFailed, setSaved } = useDashboardSave(get, put, layout);
  useLoadedDashboard(get, setLayout, setEditing);
  return (
    <Stack data-testid="dashboard-page" spacing={3}>
      <DashboardHeader
        editing={editing}
        onToggleEditing={() => {
          setEditing(!editing);
          setSaved(false);
        }}
        onDownload={() => downloadDashboard(layout)}
      />
      <MonitoringPollingSettingsProvider storageKey="network-metrics">
        <NetworkMetricProvider
          enabled={editing || layout.widgets.some(({ kind }) => kind === "network")}
        >
          {editing && (
            <DashboardEditor
              layout={layout}
              setLayout={setLayout}
              save={save}
              saved={saved}
              saveFailed={saveFailed}
            />
          )}
          <DashboardGrid editing={editing} layout={layout} setLayout={setLayout} />
        </NetworkMetricProvider>
      </MonitoringPollingSettingsProvider>
    </Stack>
  );
};
