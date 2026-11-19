import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";

/** Embeds one standalone security task workflow for authorized users. */
export const SecurityTaskFrame = ({ kind }: { kind: "integrity" | "antivirus" }): ReactElement => {
  const { requireSecurity } = useRbac();
  const { getLabel } = useLanguage();
  const title = getLabel(kind === "integrity" ? "navigation.Integrity" : "navigation.Antivirus");
  if (!requireSecurity())
    return <Alert severity="error">{getLabel("securityApps.forbidden")}</Alert>;
  return (
    <Stack spacing={2} data-testid={`${kind}-page`}>
      <Typography variant="h1">{title}</Typography>
      <iframe
        title={title}
        src={`/apps/security-tasks/${kind}/`}
        data-testid={`${kind}-frame`}
        style={{ width: "100%", minHeight: "70vh", border: 0 }}
      />
    </Stack>
  );
};
