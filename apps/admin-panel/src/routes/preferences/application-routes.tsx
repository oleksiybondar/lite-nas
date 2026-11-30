import { PreferencesApplicationSettingsPage } from "@pages/PreferencesApplicationSettingsPage";
import { PreferencesContainersSettingsPage } from "@pages/PreferencesContainersSettingsPage";
import { PreferencesLoggingSettingsPage } from "@pages/PreferencesLoggingSettingsPage";
import { PreferencesMonitoringSettingsPage } from "@pages/PreferencesMonitoringSettingsPage";
import { PreferencesProcessesPollingSettingsPage } from "@pages/PreferencesProcessesPollingSettingsPage";
import { PreferencesThemeSettingsPage } from "@pages/PreferencesThemeSettingsPage";
import { PreferencesZfsSettingsPage } from "@pages/PreferencesZfsSettingsPage";
import type { RouteObject } from "react-router-dom";

/**
 * Routes owned by application-level preferences.
 */
export const applicationPreferencesRoutes: RouteObject[] = [
  {
    element: <PreferencesApplicationSettingsPage />,
    path: "/preferences/application",
  },
  { element: <PreferencesLoggingSettingsPage />, path: "/preferences/application/logging" },
  {
    element: <PreferencesThemeSettingsPage />,
    path: "/preferences/application/theme",
  },
  {
    element: <PreferencesMonitoringSettingsPage />,
    path: "/preferences/application/monitoring",
  },
  {
    element: <PreferencesProcessesPollingSettingsPage />,
    path: "/preferences/application/monitoring/processes",
  },
  { element: <PreferencesZfsSettingsPage />, path: "/preferences/application/zfs" },
  {
    element: <PreferencesContainersSettingsPage />,
    path: "/preferences/application/containers",
  },
];
