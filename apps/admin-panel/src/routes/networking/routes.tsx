import { NetworkingLandingPage } from "@pages/NetworkingLandingPage";
import { NetworkManagementPage } from "@pages/NetworkManagementPage";
import type { RouteObject } from "react-router-dom";

/** Protected admin-panel routes for host network settings. */
export const networkingRoutes: RouteObject[] = [
  { path: "/networking", element: <NetworkingLandingPage /> },
  { path: "/networking/routes", element: <NetworkManagementPage view="routes" /> },
  { path: "/networking/firewall", element: <NetworkManagementPage view="firewall" /> },
];
