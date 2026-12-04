import { AppDashboardLayout } from "@components/layout/AppDashboardLayout";
import { BackupRestorePage } from "@pages/BackupRestorePage";
import { DashboardPage } from "@pages/DashboardPage";
import { accountsRoutes } from "@routes/accounts/routes";
import { alertsRoutes } from "@routes/alerts/routes";
import { applicationsRoutes } from "@routes/applications/routes";
import { containersRoutes } from "@routes/containers/routes";
import { loggingRoutes } from "@routes/logging/routes";
import { networkingRoutes } from "@routes/networking/routes";
import { preferencesRoutes } from "@routes/preferences/routes";
import { securityRoutes } from "@routes/security/routes";
import { sharingRoutes } from "@routes/sharing/routes";
import { storageRoutes } from "@routes/storage/routes";
import { systemRoutes } from "@routes/system/routes";
import { Navigate, type RouteObject } from "react-router-dom";

/**
 * Protected app routes rendered inside the dashboard layout.
 */
export const rootRoutes: RouteObject[] = [
  {
    children: [
      {
        element: <DashboardPage />,
        path: "/",
      },
      ...alertsRoutes,
      ...accountsRoutes,
      ...applicationsRoutes,
      ...containersRoutes,
      ...storageRoutes,
      ...networkingRoutes,
      ...sharingRoutes,
      ...systemRoutes,
      ...securityRoutes,
      ...loggingRoutes,
      { element: <BackupRestorePage />, path: "/backup-restore" },
      ...preferencesRoutes,
      {
        element: <Navigate replace to="/" />,
        path: "*",
      },
    ],
    element: <AppDashboardLayout />,
  },
];
