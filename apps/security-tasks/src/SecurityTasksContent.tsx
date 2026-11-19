import { useLanguage } from "@lite-nas/language";
import { Alert, CircularProgress } from "@mui/material";
import type { ReactElement } from "react";
import { TaskPage } from "./TaskPage";

/** Selects the authorized AIDE or ClamAV workflow after the live role check. */
export const SecurityTasksContent = ({
  access,
  antivirus,
}: {
  access: "checking" | "allowed" | "denied" | "error";
  antivirus: boolean;
}): ReactElement => {
  const { getLabel } = useLanguage();
  if (access === "checking") return <CircularProgress aria-label={getLabel("common.loading")} />;
  if (access === "denied")
    return <Alert severity="error">{getLabel("securityApps.forbidden")}</Alert>;
  if (access === "error")
    return <Alert severity="error">{getLabel("securityApps.loadFailed")}</Alert>;
  if (antivirus) return <TaskPage kind="antivirus" />;
  return (
    <>
      <TaskPage kind="integrity" />
      <TaskPage kind="baseline" />
    </>
  );
};
