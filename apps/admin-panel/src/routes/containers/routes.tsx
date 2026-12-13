import { ContainersLandingPage } from "@pages/ContainersLandingPage";
import { DockerManagerPage } from "@pages/DockerManagerPage";
import type { RouteObject } from "react-router-dom";

/** Routes owned by the standalone Containers area. */
export const containersRoutes: RouteObject[] = [
  { element: <ContainersLandingPage />, path: "/containers" },
  { element: <DockerManagerPage view="containers" />, path: "/containers/containers" },
  { element: <DockerManagerPage view="images" />, path: "/containers/images" },
  { element: <DockerManagerPage view="networks" />, path: "/containers/networks" },
  { element: <DockerManagerPage view="topology" />, path: "/containers/topology" },
];
