import { StorageLandingPage } from "@pages/StorageLandingPage";
import { ZFSManagerPage } from "@pages/ZFSManagerPage";
import type { RouteObject } from "react-router-dom";

/** Admin-only Storage routes served by the standalone ZFS manager UI. */
export const storageRoutes: RouteObject[] = [
  { element: <StorageLandingPage />, path: "/storage" },
  { element: <StorageLandingPage />, path: "/storage/zfs" },
  ...(["pools", "datasets", "volumes", "snapshots"] as const).map((view) => ({
    element: <ZFSManagerPage view={view} />,
    path: `/storage/zfs/${view}`,
  })),
];
