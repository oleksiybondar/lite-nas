import { useLanguage } from "@lite-nas/language";
import DeleteOutlineIcon from "@mui/icons-material/DeleteOutline";
import PlayArrowIcon from "@mui/icons-material/PlayArrow";
import StopIcon from "@mui/icons-material/Stop";
import { Box, Chip, IconButton, Paper, Stack, Tooltip, Typography } from "@mui/material";
import type { ReactElement } from "react";
import { DockerInventoryList } from "./DockerInventoryList";
import { DockerNetworkChips } from "./DockerNetworkChips";
import { formatBytes } from "./formatBytes";
import type { DockerContainer } from "./schemas";

/** Props for the container inventory and its fixed actions. */
type Props = {
  containers: DockerContainer[];
  busy: boolean;
  action: (kind: "start" | "stop" | "remove" | "delete-image", id: string) => Promise<void>;
};

/** Renders container cards with state, Docker-reported uptime, and valid actions. */
export const DockerContainerList = ({ containers, busy, action }: Props): ReactElement => {
  return (
    <DockerInventoryList
      items={containers}
      view="containers"
      renderItem={(container) => (
        <ContainerCard key={container.id} container={container} busy={busy} action={action} />
      )}
    />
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
        <ContainerStats container={container} />
        <DockerNetworkChips attachments={container.networks} />
      </Stack>
    </Paper>
  );
};

/** Maps CPU utilization to the card's theme colors. */
const cpuUsageColor = (percent: number): string => {
  if (percent < 30) return "info.main";
  if (percent < 60) return "success.main";
  if (percent < 90) return "warning.main";
  return "error.main";
};

/** Displays uptime and available resource readings in a single row. */
const ContainerStats = ({ container }: { container: DockerContainer }): ReactElement => {
  const { getLabel } = useLanguage();
  const running = container.state === "running";
  return (
    <Stack
      component="dl"
      direction="row"
      sx={{ columnGap: 2, m: 0, overflowX: "auto", whiteSpace: "nowrap" }}
    >
      <ContainerStat
        label={getLabel(running ? "docker.uptime" : "docker.lastStatus")}
        value={container.status}
      />
      {(running || container.state === "paused") && <ContainerUsage usage={container.usage} />}
    </Stack>
  );
};

/** Formats the measured readings for active containers. */
const ContainerUsage = ({ usage }: { usage: DockerContainer["usage"] }): ReactElement => {
  const { getLabel, language } = useLanguage();
  const { cpu_percent: cpu, ram_bytes: ram, swap_bytes: swap } = usage ?? {};
  const percent = new Intl.NumberFormat(language, { style: "percent", maximumFractionDigits: 1 });
  return (
    <>
      <ContainerStat
        label={getLabel("docker.cpuUsage")}
        value={cpu === undefined ? undefined : percent.format(cpu / 100)}
        color={cpu === undefined ? undefined : cpuUsageColor(cpu)}
      />
      <ContainerStat
        label={getLabel("docker.ramUsage")}
        value={ram === undefined ? undefined : formatBytes(ram)}
      />
      <ContainerStat
        label={getLabel("docker.swapUsage")}
        value={swap === undefined ? undefined : formatBytes(swap)}
      />
    </>
  );
};

/** Pairs a muted label with a prominent value in the status row. */
const ContainerStat = ({
  label,
  value,
  color,
}: {
  label: string;
  value: string | undefined;
  color?: string;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack direction="row" alignItems="baseline" spacing={0.75} sx={{ flexShrink: 0 }}>
      <Typography component="dt" variant="caption" color="text.secondary">
        {label}:
      </Typography>
      <Typography
        component="dd"
        variant="body2"
        sx={{
          color: color ?? (value === undefined ? "text.secondary" : "text.primary"),
          fontWeight: 700,
          fontVariantNumeric: "tabular-nums",
        }}
      >
        {value ?? getLabel("docker.usageUnavailable")}
      </Typography>
    </Stack>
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
