import { useLanguage } from "@lite-nas/language";
import { Alert, Button, CircularProgress, Stack, Tab, Tabs, Typography } from "@mui/material";
import { type ReactElement, useState } from "react";
import { DockerContainerList } from "./DockerContainerList";
import { DockerImageList } from "./DockerImageList";
import type { useDockerManager } from "./useDockerManager";

/** The authorized inventory and management controls. */
export const DockerManagerWorkspace = ({
  manager,
}: {
  manager: ReturnType<typeof useDockerManager>;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const { containers, images, loading, busy, errorKey, refresh, action } = manager;
  const [tab, setTab] = useState(0);
  return (
    <Stack spacing={2} data-testid="docker-manager-workspace">
      <Typography>{getLabel("docker.summary")}</Typography>
      <Button
        onClick={() => void refresh()}
        disabled={loading || busy}
        data-testid="docker-refresh-button"
      >
        {getLabel("docker.refresh")}
      </Button>
      {errorKey && <Alert severity="error">{getLabel(errorKey)}</Alert>}
      {loading && <CircularProgress aria-label={getLabel("docker.loading")} />}
      <Tabs
        value={tab}
        onChange={(_, value: number) => setTab(value)}
        aria-label={getLabel("docker.title")}
      >
        <Tab label={getLabel("docker.containers")} data-testid="docker-containers-tab" />
        <Tab label={getLabel("docker.images")} data-testid="docker-images-tab" />
      </Tabs>
      {tab === 0 ? (
        <DockerContainerList containers={containers} busy={busy} action={action} />
      ) : (
        <DockerImageList images={images} busy={busy} action={action} />
      )}
    </Stack>
  );
};
