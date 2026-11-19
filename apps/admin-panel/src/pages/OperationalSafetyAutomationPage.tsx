import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";

/** Embeds the standalone Operational Automation workflow for administrators. */
export const OperationalSafetyAutomationPage = (): ReactElement => {
  const { requireAdmin } = useRbac();
  const { getLabel } = useLanguage();
  const title = getLabel("admin.operationalSafety.title");
  if (!requireAdmin())
    return <Alert severity="error">{getLabel("automationApp.adminRequired")}</Alert>;
  return (
    <Stack spacing={2} data-testid="operational-automation-embed">
      <Typography variant="h1">{title}</Typography>
      <iframe
        title={title}
        src="/apps/automation/operational/"
        data-testid="operational-automation-frame"
        style={{ width: "100%", minHeight: "70vh", border: 0 }}
      />
    </Stack>
  );
};
