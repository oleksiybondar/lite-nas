import {
  BackgroundTaskActions,
  BackgroundTaskProgress,
  BackgroundTaskProvider,
  useBackgroundTask,
} from "@lite-nas/background-task";
import { useLanguage } from "@lite-nas/language";
import Alert from "@mui/material/Alert";
import FormControlLabel from "@mui/material/FormControlLabel";
import Stack from "@mui/material/Stack";
import Switch from "@mui/material/Switch";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useEffect, useMemo, useState } from "react";
import {
  cancelGalleryScan,
  getGalleryScan,
  latestGalleryScan,
  startCaptionScan,
  startGalleryScan,
  startTranslationScan,
  startVectorScan,
} from "./moments-data";
import type { GalleryScan } from "./schemas";

/** Identifies jobs that should keep refreshing their visible progress. */
const scanIsActive = (scan: GalleryScan | null): boolean =>
  scan?.status === "PENDING" || scan?.status === "DISCOVERING" || scan?.status === "RUNNING";

/** Localized labels for the three supported gallery job kinds. */
const scanTextKeys = {
  MEDIA: {
    title: "moments.scan.media",
    description: "moments.scan.descriptionMedia",
    start: "moments.scan.scanMedia",
  },
  CAPTION: {
    title: "moments.scan.captions",
    description: "moments.scan.descriptionCaptions",
    start: "moments.scan.generateCaptions",
  },
  VECTOR: {
    title: "moments.scan.vectors",
    description: "moments.scan.descriptionVectors",
    start: "moments.scan.generateVectors",
  },
  TRANSLATION: {
    title: "moments.scan.translations",
    description: "moments.scan.descriptionTranslations",
    start: "moments.scan.generateTranslations",
  },
} as const;

/** Starts the selected gallery job through its validated API action. */
const startSelectedScan = (
  galleryId: string,
  kind: GalleryScan["kind"],
  force: boolean,
): Promise<GalleryScan> => {
  if (kind === "CAPTION") return startCaptionScan(galleryId, force);
  if (kind === "VECTOR") return startVectorScan(galleryId);
  if (kind === "TRANSLATION") return startTranslationScan(galleryId, force);
  return startGalleryScan(galleryId);
};

/** Starts, monitors, and cancels one kind of saved gallery scan. */
export const GalleryScanControls = ({
  galleryId,
  open,
  kind = "MEDIA",
}: {
  galleryId: string;
  open: boolean;
  kind?: GalleryScan["kind"];
}): ReactElement => {
  const { getLabel } = useLanguage();
  // Load an existing scan even when the editor starts closed; later openings refresh it.
  const [hasOpened, setHasOpened] = useState(open);
  useEffect(() => {
    if (open) setHasOpened(true);
  }, [open]);
  const label = getLabel(scanTextKeys[kind].title);
  const adapter = useMemo(
    () => ({
      loadLatest: () => latestGalleryScan(galleryId, kind),
      poll: getGalleryScan,
      getId: (scan: GalleryScan) => scan.id,
      isActive: scanIsActive,
    }),
    [galleryId, kind],
  );

  return (
    <BackgroundTaskProvider
      key={`${galleryId}-${kind}`}
      taskKey={`${galleryId}-${kind}`}
      adapter={adapter}
      enabled={open || !hasOpened}
      loadFailedMessage={getLabel("moments.scan.loadingStatus").replace("{kind}", label)}
      refreshFailedMessage={getLabel("moments.scan.refreshFailed").replace("{kind}", label)}
    >
      <GalleryScanControlsContent galleryId={galleryId} kind={kind} label={label} />
    </BackgroundTaskProvider>
  );
};

/** Renders gallery-specific actions and counters using the shared task lifecycle. */
// biome-ignore lint/complexity/noExcessiveCognitiveComplexity: Domain-specific start, cancellation, and scan counters belong in this control.
function GalleryScanControlsContent({
  galleryId,
  kind,
  label,
}: {
  galleryId: string;
  kind: GalleryScan["kind"];
  label: string;
}): ReactElement {
  const { getLabel } = useLanguage();
  const { task: scan, loading, error, execute } = useBackgroundTask<GalleryScan>();
  const [force, setForce] = useState(false);

  const start = async (): Promise<void> => {
    await execute(
      () => startSelectedScan(galleryId, kind, force),
      getLabel("moments.scan.startFailed").replace("{kind}", label),
    );
  };

  const cancel = async (): Promise<void> => {
    if (!scan) return;
    await execute(
      () => cancelGalleryScan(scan.id),
      getLabel("moments.scan.cancelFailed").replace("{kind}", label),
    );
  };

  const active = scanIsActive(scan);
  const progress =
    scan?.totalItems && scan.totalItems > 0
      ? Math.min(100, (scan.processedItems / scan.totalItems) * 100)
      : null;
  return (
    <Stack
      spacing={1.5}
      data-testid="gallery-scan-controls"
      sx={{ borderTop: 1, borderColor: "divider", pt: 2 }}
    >
      <Typography variant="h6">{label}</Typography>
      <Typography variant="body2" color="text.secondary">
        {getLabel(scanTextKeys[kind].description)}
      </Typography>
      {(kind === "CAPTION" || kind === "TRANSLATION") && (
        <FormControlLabel
          control={<Switch checked={force} onChange={(event) => setForce(event.target.checked)} />}
          label={getLabel(
            kind === "TRANSLATION" ? "moments.scan.forceTranslations" : "moments.scan.regenerate",
          )}
        />
      )}
      <BackgroundTaskActions
        active={active}
        disabled={loading}
        startLabel={getLabel(scanTextKeys[kind].start)}
        cancelLabel={getLabel("moments.scan.cancel")}
        onStart={() => void start()}
        onCancel={() => void cancel()}
      />
      <BackgroundTaskProgress active={active} label={label} value={progress}>
        {scan && <ScanProgressSummary scan={scan} />}
      </BackgroundTaskProgress>
      {scan?.errorSummary && <Alert severity="warning">{scan.errorSummary}</Alert>}
      {scan && kind === "MEDIA" && <ScanMetadataStatus scan={scan} />}
      {error && <Alert severity="error">{error}</Alert>}
    </Stack>
  );
}

/** Presents the processed and failed item counts for one scan. */
function ScanProgressSummary({ scan }: { scan: GalleryScan }): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Typography role="status" variant="body2">
      {getLabel(`moments.scan.status.${scan.status.toLowerCase()}`)} · {scan.processedItems}
      {scan.totalItems === null ? "" : ` / ${scan.totalItems}`} {getLabel("moments.scan.processed")}
      {" · "}
      {scan.successfulItems} {getLabel("moments.scan.successful")}
      {" · "}
      {scan.failedItems} {getLabel("moments.scan.failed")}
    </Typography>
  );
}

/** Shows the metadata discovery counters for a media scan. */
function ScanMetadataStatus({ scan }: { scan: GalleryScan }): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Typography variant="caption" color="text.secondary" data-testid="scan-metadata-status">
      {getLabel("moments.scan.metadataStatus")
        .replace("{published}", String(scan.metadataStatus.publishedItems))
        .replace("{metadata}", String(scan.metadataStatus.metadataItems))
        .replace("{tagged}", String(scan.metadataStatus.taggedItems))}
    </Typography>
  );
}
