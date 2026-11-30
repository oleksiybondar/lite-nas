import { isActiveLog, LogFileViewer } from "@components/logging/LogFileViewer";
import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert } from "@mui/material";
import type { ReactElement } from "react";
import { useSearchParams } from "react-router-dom";

/** Enforces the Logging role gate for direct log-file links. */
export const LogFileDetailPage = (): ReactElement | null => {
  const { requireSecurity } = useRbac();
  const { getLabel } = useLanguage();
  const [params] = useSearchParams();
  if (!requireSecurity()) return null;
  const path = params.get("path") ?? "";
  if (!isActiveLog(path))
    return <Alert severity="error">{getLabel("admin.logFiles.unavailable")}</Alert>;
  return <LogFileViewer key={path} path={path} />;
};
