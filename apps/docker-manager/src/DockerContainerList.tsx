import { useLanguage } from "@lite-nas/language";
import { Box, Button, Chip, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";
import type { DockerContainer } from "./schemas";

/** Props for the container inventory and its fixed actions. */
type Props = {
  containers: DockerContainer[];
  busy: boolean;
  action: (kind: "start" | "stop" | "remove" | "delete-image", id: string) => Promise<void>;
};

/** Renders running and stopped containers with valid state actions. */
export const DockerContainerList = ({ containers, busy, action }: Props): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack spacing={1} data-testid="docker-container-list">
      {containers.length === 0 && <Typography>{getLabel("docker.noContainers")}</Typography>}
      {containers.map((container) => (
        <Box
          key={container.id}
          data-test-class="docker-container-row"
          data-test-name={container.id}
          sx={{ p: 2, border: 1, borderColor: "divider", borderRadius: 1 }}
        >
          <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap">
            <Typography fontWeight="bold">
              {container.names.join(", ") || container.id.slice(0, 12)}
            </Typography>
            {container.is_lite_nas && (
              <Chip size="small" color="primary" label={getLabel("docker.liteNAS")} />
            )}
          </Stack>
          <Typography>
            {container.image} · {container.status}
          </Typography>
          <Box sx={{ display: "flex", flexWrap: "wrap", gap: 1, mt: 1 }}>
            <Button
              data-test-class="docker-container-action"
              data-test-name={`${container.id}:start`}
              disabled={busy || !["exited", "created"].includes(container.state)}
              onClick={() => void action("start", container.id)}
            >
              {getLabel("docker.start")}
            </Button>
            <Button
              data-test-class="docker-container-action"
              data-test-name={`${container.id}:stop`}
              disabled={busy || container.state !== "running"}
              onClick={() => void action("stop", container.id)}
            >
              {getLabel("docker.stop")}
            </Button>
            <Button
              data-test-class="docker-container-action"
              data-test-name={`${container.id}:remove`}
              disabled={busy || !["exited", "created", "dead"].includes(container.state)}
              onClick={() => void action("remove", container.id)}
            >
              {getLabel("docker.remove")}
            </Button>
          </Box>
        </Box>
      ))}
    </Stack>
  );
};
