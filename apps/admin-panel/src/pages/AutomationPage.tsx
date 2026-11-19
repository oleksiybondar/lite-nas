import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";

/** Embeds the standalone Security Automation workflow for authorized host roles. */
export const AutomationPage = (): ReactElement => {
  const { requireSecurity } = useRbac();
  const { getLabel } = useLanguage();
  const title = getLabel("navigation.Automation");
  if (!requireSecurity())
    return <Alert severity="error">{getLabel("securityApps.forbidden")}</Alert>;
  return (
    <Stack spacing={2} data-testid="security-automation-embed">
      <Typography variant="h1">{title}</Typography>
      <iframe
        title={title}
        src="/apps/automation/security/"
        data-testid="security-automation-frame"
        style={{ width: "100%", minHeight: "70vh", border: 0 }}
      />
    </Stack>
  );
};
