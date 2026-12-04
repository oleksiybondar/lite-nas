import { SharingLandingPage } from "@pages/SharingLandingPage";
import { SharingManagerPage } from "@pages/SharingManagerPage";
import type { RouteObject } from "react-router-dom";

/** Administrator routes for CIFS and NFS shares. */
export const sharingRoutes: RouteObject[] = [
  { path: "/sharing", element: <SharingLandingPage /> },
  { path: "/sharing/cifs", element: <SharingLandingPage section="cifs" /> },
  {
    path: "/sharing/cifs/shares",
    element: <SharingManagerPage key="cifs-shares" protocol="cifs" />,
  },
  {
    path: "/sharing/cifs/users",
    element: <SharingManagerPage key="cifs-users" protocol="cifs" view="users" />,
  },
  { path: "/sharing/nfs", element: <SharingManagerPage key="nfs" protocol="nfs" /> },
];
