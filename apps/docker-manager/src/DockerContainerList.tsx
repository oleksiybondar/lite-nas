import { useLanguage } from "@lite-nas/language";
import DeleteOutlineIcon from "@mui/icons-material/DeleteOutline";
import PlayArrowIcon from "@mui/icons-material/PlayArrow";
import StopIcon from "@mui/icons-material/Stop";
import { Box, Chip, IconButton, Paper, Stack, Tooltip, Typography } from "@mui/material";
import type { ReactElement } from "react";
import type { DockerContainer } from "./schemas";

/** Props for the container inventory and its fixed actions. */
type Props = {
  containers: DockerContainer[];
  busy: boolean;
  action: (kind: "start" | "stop" | "remove" | "delete-image", id: string) => Promise<void>;
};

/** Renders container cards with state, Docker-reported uptime, and valid actions. */
export const DockerContainerList = ({ containers, busy, action }: Props): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack spacing={1.5} data-testid="docker-container-list">
      {containers.length === 0 && <Typography>{getLabel("docker.noContainers")}</Typography>}
      {containers.map((container) => (
        <ContainerCard key={container.id} container={container} busy={busy} action={action} />
      ))}
    </Stack>
  );
};

/** Displays one container using the service card's header and metadata rows. */
const ContainerCard = ({
  container,
  busy,
  action,
}: {
  container: DockerContainer;
  busy: boolean;
  action: Props["action"];
}): ReactElement => {
  const { getLabel } = useLanguage();
  const running = container.state === "running";
  return (
    <Paper
      variant="outlined"
      data-test-class="docker-container-row"
      data-test-name={container.id}
      sx={{ p: 2 }}
    >
      <Stack spacing={1.5}>
        <Stack
          alignItems={{ md: "center", xs: "flex-start" }}
          direction={{ md: "row", xs: "column" }}
          justifyContent="space-between"
          spacing={1.5}
        >
          <ContainerHeading container={container} />
          <ContainerActions container={container} busy={busy} action={action} />
        </Stack>
        <Stack direction="row" flexWrap="wrap" gap={1} useFlexGap>
          <Chip
            size="small"
            color={running ? "success" : "default"}
            label={`${getLabel("docker.status")}: ${container.state}`}
          />
          {container.is_lite_nas && (
            <Chip size="small" color="primary" label={getLabel("docker.liteNAS")} />
          )}
        </Stack>
        <Stack direction="row" flexWrap="wrap" gap={1} useFlexGap>
          <Chip
            size="small"
            variant="outlined"
            label={`${getLabel(running ? "docker.uptime" : "docker.lastStatus")}: ${container.status}`}
          />
        </Stack>
      </Stack>
    </Paper>
  );
};

/** Displays the container name and image beside a state indicator. */
const ContainerHeading = ({ container }: { container: DockerContainer }): ReactElement => (
  <Stack alignItems="center" direction="row" spacing={1.25} minWidth={0}>
    <Box
      aria-hidden="true"
      component="span"
      sx={{
        bgcolor: container.state === "running" ? "success.main" : "text.disabled",
        borderRadius: "50%",
        flexShrink: 0,
        height: 12,
        width: 12,
      }}
    />
    <Stack minWidth={0} spacing={0.25}>
      <Typography variant="h6" sx={{ overflowWrap: "anywhere" }}>
        {container.names.join(", ") || container.id.slice(0, 12)}
      </Typography>
      <Typography color="text.secondary" variant="body2" sx={{ overflowWrap: "anywhere" }}>
        {container.image}
      </Typography>
    </Stack>
  </Stack>
);

/** Shows the supported container actions as labeled icon buttons. */
const ContainerActions = ({
  container,
  busy,
  action,
}: {
  container: DockerContainer;
  busy: boolean;
  action: Props["action"];
}): ReactElement => {
  const { getLabel } = useLanguage();
  const name = container.names.join(", ") || container.id.slice(0, 12);
  const actions = [
    {
      kind: "start" as const,
      enabled: ["exited", "created"].includes(container.state),
      color: "primary" as const,
      icon: <PlayArrowIcon />,
    },
    {
      kind: "stop" as const,
      enabled: container.state === "running",
      color: "warning" as const,
      icon: <StopIcon />,
    },
    {
      kind: "remove" as const,
      enabled: ["exited", "created", "dead"].includes(container.state),
      color: "error" as const,
      icon: <DeleteOutlineIcon />,
    },
  ];
  return (
    <Stack direction="row" spacing={0.5}>
      {actions.map(({ kind, enabled, color, icon }) => (
        <Tooltip key={kind} title={getLabel(`docker.${kind}`)}>
          <span>
            <IconButton
              aria-label={`${getLabel(`docker.${kind}`)} ${name}`}
              data-test-class="docker-container-action"
              data-test-name={`${container.id}:${kind}`}
              disabled={busy || !enabled}
              onClick={() => void action(kind, container.id)}
              color={color}
            >
              {icon}
            </IconButton>
          </span>
        </Tooltip>
      ))}
    </Stack>
  );
};
