import { LogFileViewer } from "@components/logging/LogFileViewer";
import { useRbac } from "@hooks/useRbac";
import type { ReactElement } from "react";

/** Opens the log file viewer for security officers and administrators. */
export const LogFilesPage = (): ReactElement | null => {
  const { requireSecurity } = useRbac();
  return requireSecurity() ? <LogFileViewer /> : null;
};
