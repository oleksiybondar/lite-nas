import { useLanguage } from "@lite-nas/language";
import {
  dockerInventoryPageSizes,
  readDockerInventoryPageSize,
  saveDockerInventoryPageSize,
} from "@lite-nas/settings";
import { Alert, MenuItem, Stack, TextField, Typography } from "@mui/material";
import { type ReactElement, useState } from "react";

/** Sets the browser preference used by the Docker inventories. */
export const PreferencesContainersSettingsPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  const [pageSizes, setPageSizes] = useState(() => ({
    containers: readDockerInventoryPageSize("containers"),
    images: readDockerInventoryPageSize("images"),
    networks: readDockerInventoryPageSize("networks"),
  }));
  const labels = {
    containers: "docker.itemsPerPage",
    images: "docker.imagesPerPage",
    networks: "docker.networksPerPage",
  } as const;
  const [failed, setFailed] = useState(false);

  return (
    <Stack data-testid="preferences-containers-settings-page" maxWidth="720px" spacing={3}>
      <Stack spacing={1}>
        <Typography variant="h1" data-testid="preferences-containers-settings-title">
          {getLabel("docker.containers")}
        </Typography>
        <Typography color="text.secondary">{getLabel("docker.settingsSummary")}</Typography>
      </Stack>
      {(["containers", "images", "networks"] as const).map((view) => (
        <TextField
          key={view}
          select
          label={getLabel(labels[view])}
          value={pageSizes[view]}
          data-testid={`${view}-page-size`}
          onChange={(event) => {
            const size = Number(event.target.value);
            try {
              saveDockerInventoryPageSize(view, size);
              setPageSizes((current) => ({ ...current, [view]: size }));
              setFailed(false);
            } catch {
              setFailed(true);
            }
          }}
        >
          {dockerInventoryPageSizes.map((size) => (
            <MenuItem key={size} value={size}>
              {size}
            </MenuItem>
          ))}
        </TextField>
      ))}
      {failed && <Alert severity="error">{getLabel("docker.settingsFailed")}</Alert>}
    </Stack>
  );
};
