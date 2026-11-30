import { AutomatedAuditPage } from "@pages/AutomatedAuditPage";
import { JournalPage } from "@pages/JournalPage";
import { LogFilesPage } from "@pages/LogFilesPage";
import { LogsLandingPage } from "@pages/LogsLandingPage";
import { AutomatedAuditProvider } from "@providers/AutomatedAuditProvider";
import { Navigate, type RouteObject } from "react-router-dom";

/** Logging pages and compatibility redirects for existing bookmarks. */
export const loggingRoutes: RouteObject[] = [
  { element: <LogsLandingPage />, path: "/logging" },
  { element: <JournalPage />, path: "/logging/journal" },
  { element: <LogFilesPage />, path: "/logging/files" },
  {
    element: (
      <AutomatedAuditProvider>
        <AutomatedAuditPage />
      </AutomatedAuditProvider>
    ),
    path: "/logging/automated-audit",
  },
  { element: <Navigate replace to="/logging" />, path: "/security/logs" },
  { element: <Navigate replace to="/logging/journal" />, path: "/security/journal" },
  { element: <Navigate replace to="/logging/journal" />, path: "/security/logs/journal" },
  {
    element: <Navigate replace to="/logging/automated-audit" />,
    path: "/security/logs/automated-audit",
  },
];
