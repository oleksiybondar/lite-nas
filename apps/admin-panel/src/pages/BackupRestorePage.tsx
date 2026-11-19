import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";

/** Hosts the standalone Backup and Restore workflow for administrators. */
export const BackupRestorePage = (): ReactElement => {
  const { requireAdmin } = useRbac();
  const { getLabel } = useLanguage();
  const title = getLabel("admin.backup.title");
  if (!requireAdmin()) return <Alert severity="error">{getLabel("backupApp.forbidden")}</Alert>;
  return (
    <Stack spacing={2} data-testid="backup-restore-page">
      <Typography variant="h1" data-testid="backup-restore-title">
        {title}
      </Typography>
      <iframe
        title={title}
        src="/apps/backup-restore/"
        data-testid="backup-restore-frame"
        style={{ width: "100%", minHeight: "70vh", border: 0 }}
      />
    </Stack>
  );
};
