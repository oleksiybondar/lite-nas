import { LanguageSelector, useLanguage } from "@lite-nas/language";
import { Alert, Box, CircularProgress, Stack, Typography } from "@mui/material";
import type { ReactElement, ReactNode } from "react";
import { DockerManagerWorkspace } from "./DockerManagerWorkspace";
import { useDockerManager } from "./useDockerManager";

/** Shows the standalone Docker UI after a live role check. */
export const DockerManagerPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  const manager = useDockerManager();
  let content: ReactNode = <Alert severity="error">{getLabel("docker.loadFailed")}</Alert>;
  if (manager.access === "allowed") {
    content = <DockerManagerWorkspace manager={manager} />;
  } else if (manager.access === "checking") {
    content = <CircularProgress aria-label={getLabel("docker.loading")} />;
  } else if (manager.access === "denied") {
    content = <Alert severity="error">{getLabel("docker.forbidden")}</Alert>;
  }
  return (
    <Stack spacing={2} sx={{ p: 2 }} data-testid="docker-manager-app">
      <Box sx={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 2 }}>
        <Typography variant="h4" data-testid="docker-manager-app-title">
          {getLabel("docker.title")}
        </Typography>
        <LanguageSelector />
      </Box>
      {content}
    </Stack>
  );
};
