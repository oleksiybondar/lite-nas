import { LanguageSelector, useLanguage } from "@lite-nas/language";
import { Alert, Box, CircularProgress, Stack, Typography } from "@mui/material";
import type { ReactElement, ReactNode } from "react";
import { useDockerManager } from "./DockerManagerContext";
import { DockerManagerWorkspace } from "./DockerManagerWorkspace";
import type { DockerView } from "./schemas";

/** Shows one standalone Docker inventory view after a live role check. */
export const DockerManagerPage = ({ view }: { view: DockerView }): ReactElement => {
  const { getLabel } = useLanguage();
  const { access, errorDetail } = useDockerManager();
  let content: ReactNode = (
    <Alert severity="error">
      {getLabel("docker.loadFailed")} {errorDetail}
    </Alert>
  );
  if (access === "allowed") {
    content = <DockerManagerWorkspace view={view} />;
  } else if (access === "checking") {
    content = <CircularProgress aria-label={getLabel("docker.loading")} />;
  } else if (access === "denied") {
    content = <Alert severity="error">{getLabel("docker.forbidden")}</Alert>;
  }
  return (
    <Stack spacing={2} sx={{ p: 2 }} data-testid="docker-manager-app">
      <Box sx={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 2 }}>
        <Typography variant="h4" data-testid="docker-manager-app-title">
          {getLabel(`docker.${view}`)}
        </Typography>
        <LanguageSelector />
      </Box>
      {content}
    </Stack>
  );
};
