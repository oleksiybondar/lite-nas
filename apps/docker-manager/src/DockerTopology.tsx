import { useLanguage } from "@lite-nas/language";
import { NetworkTopology } from "@lite-nas/network-topology";
import { Stack, Typography } from "@mui/material";
import { type ReactElement, useMemo } from "react";
import { useDockerManager } from "./DockerManagerContext";

/** Shows the manually refreshed Docker inventory as a network diagram. */
export function DockerTopology(): ReactElement {
  const { getLabel } = useLanguage();
  const { containers, networks, hostInterfaces, errorKey } = useDockerManager();
  const snapshot = useMemo(
    () => ({ containers, networks, host_interfaces: hostInterfaces }),
    [containers, networks, hostInterfaces],
  );
  return (
    <Stack spacing={2} data-testid="docker-topology">
      <Typography variant="body2" color="text.secondary">
        {getLabel("docker.topologyLiveHelp")}
      </Typography>
      <NetworkTopology
        title={getLabel("docker.topology")}
        exportName="docker-topology"
        exportDisabled={errorKey === "docker.loadFailed"}
        snapshot={snapshot}
      />
    </Stack>
  );
}
