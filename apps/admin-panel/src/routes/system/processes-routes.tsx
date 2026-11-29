import { SystemTelemetryPage } from "@pages/SystemTelemetryPage/SystemTelemetryPage";
import { Navigate, type RouteObject } from "react-router-dom";

/**
 * Routes owned by system process and service inspection.
 */
export const processesRoutes: RouteObject[] = [
  {
    element: <SystemTelemetryPage category="processes" />,
    path: "/system/processes",
  },
  {
    element: <SystemTelemetryPage category="services" />,
    path: "/system/services",
  },
  {
    element: <Navigate replace to="/security/sessions" />,
    path: "/system/processes/sessions",
  },
  {
    element: <Navigate replace to="/system/processes" />,
    path: "/system/processes/processes",
  },
  {
    element: <Navigate replace to="/system/services" />,
    path: "/system/processes/services",
  },
];
