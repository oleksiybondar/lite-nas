import { useLanguage } from "@lite-nas/language";
import { Box, Button, Chip, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";
import type { DockerImage } from "./schemas";

/** Props for the complete image inventory and its deletion action. */
type Props = {
  images: DockerImage[];
  busy: boolean;
  action: (kind: "start" | "stop" | "remove" | "delete-image", id: string) => Promise<void>;
};

/** Renders all images and enables deletion only for unused images. */
export const DockerImageList = ({ images, busy, action }: Props): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack spacing={1} data-testid="docker-image-list">
      {images.length === 0 && <Typography>{getLabel("docker.noImages")}</Typography>}
      {images.map((image) => (
        <Box
          key={image.id}
          data-test-class="docker-image-row"
          data-test-name={image.id}
          sx={{ p: 2, border: 1, borderColor: "divider", borderRadius: 1 }}
        >
          <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap">
            <Typography fontWeight="bold">
              {image.repo_tags?.join(", ") || getLabel("docker.untagged")}
            </Typography>
            {image.is_lite_nas && (
              <Chip size="small" color="primary" label={getLabel("docker.liteNAS")} />
            )}
          </Stack>
          <Typography>
            {image.id.slice(7, 19)} · {getLabel(image.in_use ? "docker.inUse" : "docker.unused")}
          </Typography>
          <Button
            data-test-class="docker-image-action"
            data-test-name={image.id}
            disabled={busy || image.in_use}
            onClick={() => void action("delete-image", image.id)}
          >
            {getLabel("docker.deleteImage")}
          </Button>
        </Box>
      ))}
    </Stack>
  );
};
