import { useLanguage } from "@lite-nas/language";
import {
  readZfsInventoryPageSize,
  saveZfsInventoryPageSize,
  zfsInventoryPageSizes,
} from "@lite-nas/settings";
import { Alert, MenuItem, Stack, TextField, Typography } from "@mui/material";
import { type ReactElement, useState } from "react";

/** Sets the browser preference shared by all ZFS inventory views. */
export const PreferencesZfsSettingsPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  const [pageSize, setPageSize] = useState(readZfsInventoryPageSize);
  const [failed, setFailed] = useState(false);

  return (
    <Stack data-testid="preferences-zfs-settings-page" maxWidth="720px" spacing={3}>
      <Stack spacing={1}>
        <Typography variant="h1" data-testid="preferences-zfs-settings-title">
          {getLabel("navigation.ZFS")}
        </Typography>
        <Typography color="text.secondary">{getLabel("zfs.settingsSummary")}</Typography>
      </Stack>
      <TextField
        select
        label={getLabel("zfs.itemsPerPage")}
        value={pageSize}
        data-testid="zfs-page-size"
        onChange={(event) => {
          const size = Number(event.target.value);
          try {
            saveZfsInventoryPageSize(size);
            setPageSize(size);
            setFailed(false);
          } catch {
            setFailed(true);
          }
        }}
      >
        {zfsInventoryPageSizes.map((size) => (
          <MenuItem key={size} value={size}>
            {size}
          </MenuItem>
        ))}
      </TextField>
      {failed && <Alert severity="error">{getLabel("zfs.settingsFailed")}</Alert>}
    </Stack>
  );
};
