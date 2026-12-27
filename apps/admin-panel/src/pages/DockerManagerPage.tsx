import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Stack } from "@mui/material";
import { useTheme } from "@mui/material/styles";
import type { ReactElement } from "react";

/** Embeds one Docker inventory view for authorized host groups. */
export const DockerManagerPage = ({
  view,
}: {
  view: "containers" | "images" | "networks" | "topology";
}): ReactElement => {
  const { requireDocker } = useRbac();
  const { getLabel } = useLanguage();
  const { palette } = useTheme();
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
        data-lite-nas-theme={palette.mode}
        style={{
          width: "100%",
          minHeight: "70vh",
          border: 0,
          colorScheme: palette.mode,
          backgroundColor: palette.background.default,
        }}
      />
    </Stack>
  );
};
