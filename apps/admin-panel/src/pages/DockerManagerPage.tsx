import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";

/** Embeds the separately built Docker manager app for authorized host groups. */
export const DockerManagerPage = (): ReactElement => {
  const { requireDocker } = useRbac();
  const { getLabel } = useLanguage();
  if (!requireDocker()) {
    return <Alert severity="error">{getLabel("docker.forbidden")}</Alert>;
  }
  return (
    <Stack spacing={2} data-testid="docker-manager-page">
      <Typography variant="h1" data-testid="docker-manager-title">
        {getLabel("docker.title")}
      </Typography>
      <iframe
        title={getLabel("docker.title")}
        src="/apps/docker-manager/"
        data-testid="docker-manager-frame"
        style={{ width: "100%", minHeight: "70vh", border: 0 }}
      />
    </Stack>
  );
};
