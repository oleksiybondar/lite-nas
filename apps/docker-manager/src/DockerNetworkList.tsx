import { useLanguage } from "@lite-nas/language";
import { Chip, Paper, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";
import { DockerInventoryList } from "./DockerInventoryList";
import type { DockerNetwork } from "./schemas";

/** Renders paginated network cards with the daemon's addressing and driver metadata. */
export const DockerNetworkList = ({ networks }: { networks: DockerNetwork[] }): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <DockerInventoryList
      items={networks}
      view="networks"
      renderItem={(network) => (
        <Paper
          key={network.id}
          variant="outlined"
          data-test-class="docker-network-row"
          data-test-name={network.id}
          sx={{ p: 2 }}
        >
          <Stack spacing={1}>
            <Stack alignItems="center" direction="row" flexWrap="wrap" gap={1} useFlexGap>
              <Typography variant="h6" sx={{ overflowWrap: "anywhere" }}>
                {network.name}
              </Typography>
              {network.is_lite_nas && (
                <Chip size="small" color="primary" label={getLabel("docker.liteNAS")} />
              )}
              {network.internal && <Chip size="small" label={getLabel("docker.networkInternal")} />}
            </Stack>
            <Stack direction="row" flexWrap="wrap" gap={1} useFlexGap>
              <Chip size="small" label={`${getLabel("docker.networkDriver")}: ${network.driver}`} />
              <Chip size="small" label={`${getLabel("docker.networkScope")}: ${network.scope}`} />
            </Stack>
            {network.subnets.length > 0 && (
              <Typography color="text.secondary" variant="body2" sx={{ overflowWrap: "anywhere" }}>
                {getLabel("docker.networkSubnets")}: {network.subnets.join(", ")}
              </Typography>
            )}
            <Typography color="text.secondary" variant="body2" sx={{ overflowWrap: "anywhere" }}>
              {getLabel("docker.id")}: {network.id}
            </Typography>
          </Stack>
        </Paper>
      )}
    />
  );
};
