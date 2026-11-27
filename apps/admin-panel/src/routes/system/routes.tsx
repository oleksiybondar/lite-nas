import { OperationalSafetyAutomationPage } from "@pages/OperationalSafetyAutomationPage";
import { ServiceMonitoringPage } from "@pages/ServiceMonitoringPage";
import { SystemLandingPage } from "@pages/SystemLandingPage";
import { performanceRoutes } from "@routes/system/performance-routes";
import { processesRoutes } from "@routes/system/processes-routes";
import { sensorsRoutes } from "@routes/system/sensors-routes";
import { Navigate, type RouteObject } from "react-router-dom";

/**
 * Routes owned by the system administration area.
 */
export const systemRoutes: RouteObject[] = [
  {
    element: <SystemLandingPage />,
    path: "/system",
  },
  ...performanceRoutes,
  ...processesRoutes,
  { element: <Navigate replace to="/containers" />, path: "/system/containers" },
  ...sensorsRoutes,
  { element: <ServiceMonitoringPage />, path: "/system/service-monitoring" },
  { element: <OperationalSafetyAutomationPage />, path: "/system/automation" },
];
