import { useLanguage } from "@lite-nas/language";
import DeleteOutlineIcon from "@mui/icons-material/DeleteOutline";
import { Chip, IconButton, Paper, Stack, Tooltip, Typography } from "@mui/material";
import type { ReactElement } from "react";
import type { DockerImage } from "./schemas";

/** Props for the complete image inventory and its deletion action. */
type Props = {
  images: DockerImage[];
  busy: boolean;
  action: (kind: "start" | "stop" | "remove" | "delete-image", id: string) => Promise<void>;
};

/** Formats Docker's image byte count with binary units. */
const formatImageSize = (bytes: number): string => {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return `${Number(value.toFixed(unit === 0 ? 0 : 1))} ${units[unit]}`;
};

/** Renders image cards with size and deletion for unused images. */
export const DockerImageList = ({ images, busy, action }: Props): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack spacing={1.5} data-testid="docker-image-list">
      {images.length === 0 && <Typography>{getLabel("docker.noImages")}</Typography>}
      {images.map((image) => (
        <ImageCard key={image.id} image={image} busy={busy} action={action} />
      ))}
    </Stack>
  );
};

/** Displays an image with its usage state, size, and deletion control. */
const ImageCard = ({
  image,
  busy,
  action,
}: {
  image: DockerImage;
  busy: boolean;
  action: Props["action"];
}): ReactElement => {
  const { getLabel } = useLanguage();
  const name = image.repo_tags?.join(", ") || getLabel("docker.untagged");
  return (
    <Paper
      variant="outlined"
      data-test-class="docker-image-row"
      data-test-name={image.id}
      sx={{ p: 2 }}
    >
      <Stack spacing={1.5}>
        <Stack alignItems="center" direction="row" justifyContent="space-between" gap={1.5}>
          <Stack
            alignItems="center"
            direction="row"
            flexWrap="wrap"
            gap={1}
            minWidth={0}
            useFlexGap
          >
            <Typography variant="h6" sx={{ overflowWrap: "anywhere" }}>
              {name}
            </Typography>
            {image.is_lite_nas && (
              <Chip size="small" color="primary" label={getLabel("docker.liteNAS")} />
            )}
            <Chip
              size="small"
              color={image.in_use ? "success" : "default"}
              label={getLabel(image.in_use ? "docker.inUse" : "docker.unused")}
            />
          </Stack>
          <Tooltip title={getLabel("docker.deleteImage")}>
            <span>
              <IconButton
                aria-label={`${getLabel("docker.deleteImage")} ${name}`}
                data-test-class="docker-image-action"
                data-test-name={image.id}
                disabled={busy || image.in_use}
                onClick={() => void action("delete-image", image.id)}
                color="error"
              >
                <DeleteOutlineIcon />
              </IconButton>
            </span>
          </Tooltip>
        </Stack>
        <Stack alignItems="center" direction="row" flexWrap="wrap" gap={1} useFlexGap>
          <Typography color="text.secondary" variant="body2">
            {getLabel("docker.id")}: {image.id.slice(7, 19)}
          </Typography>
          <Chip
            size="small"
            variant="outlined"
            label={`${getLabel("docker.size")}: ${formatImageSize(image.size)}`}
          />
        </Stack>
      </Stack>
    </Paper>
  );
};
