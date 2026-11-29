import { collectAdminSettings } from "@helpers/profile-settings";
import { useApi } from "@hooks/useApi";
import Grid from "@mui/material/Grid";
import Stack from "@mui/material/Stack";
import { DashboardEditor } from "@pages/DashboardPage/DashboardEditor";
import { DashboardHeader } from "@pages/DashboardPage/DashboardHeader";
import { DashboardWidgetTile } from "@pages/DashboardPage/DashboardWidgetTile";
import { MonitoringPollingSettingsProvider } from "@providers/MonitoringPollingSettingsProvider";
import { NetworkMetricProvider } from "@providers/NetworkMetricProvider";
import {
  adminSettingsSchema,
  dashboardNetworkInterfaceSchema,
  dashboardSchema,
} from "@schemas/profile/admin-settings";
import { type ReactElement, useEffect, useState } from "react";
import { z } from "zod";

const widgetKindSchema = z.enum([
  "cpu",
  "cpu-cores",
  "ram",
  "zfs-io",
  "zfs-errors",
  "network",
  "disk",
  "processes",
  "services",
  "sensor",
]);
type Widget = z.infer<typeof dashboardSchema>["widgets"][number];
const defaults: z.infer<typeof dashboardSchema> = {
  version: 2,
  widgets: [
    { id: "cpu", kind: "cpu", width: 3, height: 1 },
    { id: "ram", kind: "ram", width: 3, height: 1 },
    { id: "zfs-io", kind: "zfs-io", width: 3, height: 1 },
    { id: "zfs-errors", kind: "zfs-errors", width: 3, height: 1 },
  ],
};

/** Keeps one tile per metric, sensor, or network interface in saved layouts. */
const uniqueWidgets = (widgets: Widget[]): Widget[] =>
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
const readRequestedWidget = (kind: Widget["kind"], params: URLSearchParams): Widget | undefined => {
  const widget = { id: crypto.randomUUID(), kind, width: 3, height: 1 as const };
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
  current: Widget[],
  setEditing: (editing: boolean) => void,
): Widget[] => {
  if (current.length >= 16) return current;
  const params = new URLSearchParams(window.location.search);
  const requested = widgetKindSchema.safeParse(params.get("add"));
  if (!requested.success) return current;

  const widget = readRequestedWidget(requested.data, params);
  if (!widget) return current;

  const next = uniqueWidgets([...current, widget]);
  if (next.length === current.length) return current;
  window.history.replaceState(window.history.state, "", window.location.pathname);
  setEditing(true);
  return next;
};

/** Reads the saved dashboard, falling back to defaults for missing or invalid profiles. */
const readDashboard = async (get: ReturnType<typeof useApi>["get"]): Promise<Widget[]> => {
  const response = await get("/f/profile/admin-panel").execute();
  if (!response.ok) return defaults.widgets;
  const parsed = adminSettingsSchema.safeParse(await response.json());
  if (!parsed.success || !parsed.data.dashboard) return defaults.widgets;
  window.localStorage.setItem(
    "lite-nas.admin-panel.dashboard",
    JSON.stringify(parsed.data.dashboard),
  );
  return uniqueWidgets(parsed.data.dashboard.widgets);
};

/** Saves the dashboard while preserving the rest of the current profile document. */
const persistDashboard = async (
  get: ReturnType<typeof useApi>["get"],
  put: ReturnType<typeof useApi>["put"],
  widgets: Widget[],
): Promise<void> => {
  const dashboard = dashboardSchema.parse({ version: 2, widgets });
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
const downloadDashboard = (widgets: Widget[]): void => {
  const blob = new Blob([JSON.stringify(dashboardSchema.parse({ version: 2, widgets }), null, 2)], {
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
  setWidgets: (widgets: Widget[]) => void,
  setEditing: (editing: boolean) => void,
): void => {
  useEffect(() => {
    let active = true;
    void readDashboard(get)
      .then((loaded) => {
        if (active) setWidgets(addRequestedWidget(loaded, setEditing));
      })
      .catch(() => {
        if (active) setWidgets(addRequestedWidget(defaults.widgets, setEditing));
      });
    return () => {
      active = false;
    };
  }, [get, setEditing, setWidgets]);
};

/** Saves the current layout and tracks the result shown in the dashboard editor. */
const useDashboardSave = (
  get: ReturnType<typeof useApi>["get"],
  put: ReturnType<typeof useApi>["put"],
  widgets: Widget[],
) => {
  const [saved, setSaved] = useState(false);
  const [saveFailed, setSaveFailed] = useState(false);
  const save = async (): Promise<void> => {
    try {
      await persistDashboard(get, put, widgets);
      setSaved(true);
      setSaveFailed(false);
    } catch {
      setSaved(false);
      setSaveFailed(true);
    }
  };
  return { save, saved, saveFailed, setSaved };
};

/** Renders a configurable six-column telemetry dashboard and persists its JSON profile. */
export const DashboardPage = (): ReactElement => {
  const { get, put } = useApi();
  const [widgets, setWidgets] = useState<Widget[]>(defaults.widgets);
  const [editing, setEditing] = useState(false);
  const { save, saved, saveFailed, setSaved } = useDashboardSave(get, put, widgets);
  useLoadedDashboard(get, setWidgets, setEditing);
  return (
    <Stack data-testid="dashboard-page" spacing={3}>
      <DashboardHeader
        editing={editing}
        onToggleEditing={() => {
          setEditing(!editing);
          setSaved(false);
        }}
        onDownload={() => downloadDashboard(widgets)}
      />
      <MonitoringPollingSettingsProvider storageKey="network-metrics">
        <NetworkMetricProvider enabled={editing || widgets.some(({ kind }) => kind === "network")}>
          {editing && (
            <DashboardEditor
              widgets={widgets}
              setWidgets={setWidgets}
              save={save}
              saved={saved}
              saveFailed={saveFailed}
            />
          )}
          <Grid
            columns={{ xs: 1, md: 6 }}
            container
            data-testid="dashboard-widget-grid"
            spacing={2}
          >
            {widgets.map((widget) => (
              <DashboardWidgetTile
                editing={editing}
                key={widget.id}
                setWidgets={setWidgets}
                widget={widget}
                widgets={widgets}
              />
            ))}
          </Grid>
        </NetworkMetricProvider>
      </MonitoringPollingSettingsProvider>
    </Stack>
  );
};
