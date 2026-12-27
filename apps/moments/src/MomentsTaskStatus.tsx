import { useLanguage } from "@lite-nas/language";
import AutoModeIcon from "@mui/icons-material/AutoMode";
import IconButton from "@mui/material/IconButton";
import Menu from "@mui/material/Menu";
import Stack from "@mui/material/Stack";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useId, useState } from "react";
import { MomentsTaskRow } from "./MomentsTaskRow";
import type { GalleryScan } from "./schemas";
import type { ActiveGalleryScan } from "./useActiveGalleryScans";
import { useActiveGalleryScans } from "./useActiveGalleryScans";

const kindKeys: Record<GalleryScan["kind"], string> = {
  MEDIA: "moments.scan.media",
  CAPTION: "moments.scan.captions",
  VECTOR: "moments.scan.vectors",
  TRANSLATION: "moments.scan.translations",
};

/** Gives the header button the first job's album, kind, and progress. */
const headerTaskLabel = (jobs: ActiveGalleryScan[], getLabel: (key: string) => string): string => {
  const first = jobs[0];
  if (!first) return getLabel("moments.tasks.title");
  const extra = jobs.length > 1 ? ` +${jobs.length - 1}` : "";
  const progress =
    first.scan.totalItems === null
      ? getLabel(`moments.scan.status.${first.scan.status.toLowerCase()}`)
      : `${first.scan.processedItems}/${first.scan.totalItems}`;
  return `${first.galleryName}: ${getLabel(kindKeys[first.scan.kind])} ${progress}${extra}`;
};

/** Shows current gallery work in the authenticated header. */
export const MomentsTaskStatus = (): ReactElement | null => {
  const { getLabel } = useLanguage();
  const menuId = useId();
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const { jobs, failed } = useActiveGalleryScans();
  if (!failed && jobs.length === 0) return null;
  const taskLabel = headerTaskLabel(jobs, getLabel);
  return (
    <>
      <Tooltip title={taskLabel}>
        <IconButton
          data-testid="moments-task-status-button"
          aria-label={taskLabel}
          aria-controls={anchor ? menuId : undefined}
          aria-haspopup="menu"
          aria-expanded={anchor ? "true" : undefined}
          onClick={(event) => setAnchor(event.currentTarget)}
        >
          <AutoModeIcon />
        </IconButton>
      </Tooltip>
      <Menu id={menuId} anchorEl={anchor} open={anchor !== null} onClose={() => setAnchor(null)}>
        <TaskMenuContent jobs={jobs} failed={failed} getLabel={getLabel} />
      </Menu>
    </>
  );
};

/** Renders the active task list and its loading-failure or empty state. */
function TaskMenuContent({
  jobs,
  failed,
  getLabel,
}: {
  jobs: ActiveGalleryScan[];
  failed: boolean;
  getLabel: (key: string) => string;
}): ReactElement {
  return (
    <Stack
      spacing={1.5}
      sx={{ p: 2, minWidth: 300, maxWidth: 420 }}
      data-testid="moments-active-tasks"
    >
      <Typography variant="h6">{getLabel("moments.tasks.title")}</Typography>
      {failed && <Typography color="error">{getLabel("moments.tasks.loadFailed")}</Typography>}
      {!failed && jobs.length === 0 && <Typography>{getLabel("moments.tasks.empty")}</Typography>}
      {jobs.map((job) => (
        <MomentsTaskRow key={job.scan.id} job={job} kindLabel={getLabel(kindKeys[job.scan.kind])} />
      ))}
    </Stack>
  );
}
