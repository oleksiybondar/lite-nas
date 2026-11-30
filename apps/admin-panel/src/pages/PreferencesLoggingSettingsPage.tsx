import { readLoggingPageSize, saveLoggingPageSize } from "@helpers/logging-settings";
import { useLanguage } from "@lite-nas/language";
import { Alert, MenuItem, Stack, TextField, Typography } from "@mui/material";
import { loggingPageSizes } from "@schemas/profile/logging-settings";
import { type ReactElement, useState } from "react";

/** Sets the browser preference shared by journal and file log entry tables. */
export const PreferencesLoggingSettingsPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  const [size, setSize] = useState(readLoggingPageSize);
  const [failed, setFailed] = useState(false);

  /** Applies a supported page size and reports browser storage failures. */
  function changeSize(value: string): void {
    try {
      saveLoggingPageSize(Number(value));
      setSize(Number(value));
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }

  return (
    <Stack spacing={2}>
      <Typography variant="h1">{getLabel("navigation.Logging")}</Typography>
      <TextField
        select
        label={getLabel("admin.logFiles.pageSize")}
        value={size}
        data-testid="logging-page-size"
        onChange={(event) => changeSize(event.target.value)}
      >
        {loggingPageSizes.map((option) => (
          <MenuItem key={option} value={option}>
            {option}
          </MenuItem>
        ))}
      </TextField>
      {failed && <Alert severity="error">{getLabel("admin.logFiles.settingsFailed")}</Alert>}
    </Stack>
  );
};
