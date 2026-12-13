import { useLanguage } from "@lite-nas/language";
import { Chip, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";
import type { DockerNetworkAttachment } from "./schemas";

/** Shows each reported network with the endpoint addresses Docker has assigned. */
export const DockerNetworkChips = ({
  attachments,
}: {
  attachments?: DockerNetworkAttachment[];
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack alignItems="center" direction="row" flexWrap="wrap" gap={1} useFlexGap>
      <Typography variant="caption" color="text.secondary">
        {getLabel("docker.networkAttachments")}
      </Typography>
      {attachments?.length ? (
        attachments.map(({ network_id, name, ipv4, ipv6 }) => (
          <Chip
            key={JSON.stringify([network_id, name, ipv4, ipv6])}
            label={[name, ipv4, ipv6].filter(Boolean).join(" · ")}
            size="small"
            variant="outlined"
          />
        ))
      ) : (
        <Typography variant="body2" color="text.secondary">
          {getLabel("docker.topologyUnattached")}
        </Typography>
      )}
    </Stack>
  );
};
