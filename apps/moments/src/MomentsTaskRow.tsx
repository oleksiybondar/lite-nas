import { useLanguage } from "@lite-nas/language";
import LinearProgress from "@mui/material/LinearProgress";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import type { ActiveGalleryScan } from "./useActiveGalleryScans";

/** Shows one job's album, kind, state, and completed-item progress. */
export const MomentsTaskRow = ({
  job,
  kindLabel,
}: {
  job: ActiveGalleryScan;
  kindLabel: string;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const { scan, galleryName } = job;
  const progress =
    scan.totalItems && scan.totalItems > 0
      ? Math.min(100, (scan.processedItems / scan.totalItems) * 100)
      : null;
  return (
    <Stack spacing={0.5} data-test-class="moments-active-task" data-test-name={scan.id}>
      <Typography>
        {galleryName} · {kindLabel}
      </Typography>
      <Typography variant="body2" color="text.secondary">
        {getLabel(`moments.scan.status.${scan.status.toLowerCase()}`)} · {scan.processedItems}
        {scan.totalItems === null ? "" : ` / ${scan.totalItems}`}{" "}
        {getLabel("moments.scan.processed")}
      </Typography>
      <LinearProgress
        variant={progress === null ? "indeterminate" : "determinate"}
        value={progress ?? undefined}
      />
    </Stack>
  );
};
