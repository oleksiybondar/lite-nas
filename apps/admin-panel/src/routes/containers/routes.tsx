import { DockerManagerPage } from "@pages/DockerManagerPage";
import type { RouteObject } from "react-router-dom";

/** Routes owned by the standalone Containers area. */
export const containersRoutes: RouteObject[] = [
  { element: <DockerManagerPage />, path: "/containers" },
];
