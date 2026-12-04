import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Stack } from "@mui/material";
import type { ReactElement } from "react";

/** Embeds one Docker inventory view for authorized host groups. */
export const DockerManagerPage = ({
  view,
}: {
  view: "containers" | "images" | "networks";
}): ReactElement => {
  const { requireDocker } = useRbac();
  const { getLabel } = useLanguage();
  const title = getLabel(`docker.${view}`);
  if (!requireDocker()) {
    return <Alert severity="error">{getLabel("docker.forbidden")}</Alert>;
  }
  return (
    <Stack spacing={2} data-testid="docker-manager-page">
      <iframe
        title={title}
        src={`/apps/docker-manager/${view}/`}
        data-testid="docker-manager-frame"
        style={{ width: "100%", minHeight: "70vh", border: 0 }}
      />
    </Stack>
  );
};
