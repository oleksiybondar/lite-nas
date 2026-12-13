import { useLanguage } from "@lite-nas/language";
import { NetworkTopology } from "@lite-nas/network-topology";
import { Stack, Tab, Tabs, Typography } from "@mui/material";
import { type ReactElement, useMemo, useState } from "react";
import { useDockerManager } from "./DockerManagerContext";
import { intendedTopology } from "./intendedTopology";

/** Shows the intended design and the manually refreshed Docker inventory as network diagrams. */
export function DockerTopology(): ReactElement {
  const { getLabel } = useLanguage();
  const { containers, networks, hostInterfaces, errorKey } = useDockerManager();
  const [view, setView] = useState<"intended" | "live">("intended");
  const snapshot = useMemo(
    () => ({ containers, networks, host_interfaces: hostInterfaces }),
    [containers, networks, hostInterfaces],
  );
  const title = getLabel(view === "intended" ? "docker.topologyIntended" : "docker.topologyLive");

  return (
    <Stack spacing={2} data-testid="docker-topology">
      <Tabs
        value={view}
        aria-label={getLabel("docker.topology")}
        onChange={(_, value: "intended" | "live") => setView(value)}
      >
        <Tab value="intended" label={getLabel("docker.topologyIntended")} />
        <Tab value="live" label={getLabel("docker.topologyLive")} />
      </Tabs>
      <Typography variant="body2" color="text.secondary">
        {getLabel(view === "intended" ? "docker.topologyIntendedHelp" : "docker.topologyLiveHelp")}
      </Typography>
      <NetworkTopology
        key={view}
        title={title}
        exportName="docker-topology"
        exportDisabled={view === "live" && errorKey === "docker.loadFailed"}
        {...(view === "intended" ? { graph: intendedTopology(getLabel) } : { snapshot })}
      />
    </Stack>
  );
}
