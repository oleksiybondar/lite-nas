import { useLanguage } from "@lite-nas/language";
import CancelOutlinedIcon from "@mui/icons-material/CancelOutlined";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Checkbox from "@mui/material/Checkbox";
import IconButton from "@mui/material/IconButton";
import Stack from "@mui/material/Stack";
import Switch from "@mui/material/Switch";
import Table from "@mui/material/Table";
import TableBody from "@mui/material/TableBody";
import TableCell from "@mui/material/TableCell";
import TableHead from "@mui/material/TableHead";
import TableRow from "@mui/material/TableRow";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useEffect, useMemo, useRef, useState } from "react";
import {
  cancelGalleryScan,
  getGalleryScan,
  getGalleryScanBatch,
  latestGalleryScan,
  latestGalleryScanBatch,
  startGalleryScanBatch,
} from "./moments-data";
import type { GalleryScan, GalleryScanBatch } from "./schemas";

/** Submission order for a selected batch of gallery jobs. */
const kinds = ["MEDIA", "CAPTION", "TRANSLATION", "VECTOR"] as const;
type Kind = (typeof kinds)[number];
type Flags = Record<Kind, boolean>;
type Statuses = Record<Kind, GalleryScan | null>;

const labels: Record<Kind, string> = {
  MEDIA: "moments.scan.media",
  CAPTION: "moments.scan.captions",
  TRANSLATION: "moments.scan.translations",
  VECTOR: "moments.scan.vectors",
};
const allSelected: Flags = { MEDIA: true, CAPTION: true, TRANSLATION: true, VECTOR: true };
const noForce: Flags = { MEDIA: false, CAPTION: false, TRANSLATION: false, VECTOR: false };
const noStatuses: Statuses = { MEDIA: null, CAPTION: null, TRANSLATION: null, VECTOR: null };

/** Collections have no source media scan or image caption job. */
const availableScanKinds = (galleryType: "ALBUM" | "COLLECTION"): readonly Kind[] =>
  galleryType === "ALBUM" ? kinds : kinds.slice(2);

/** Only the caption and translation API routes support forced regeneration. */
const supportsForce = (kind: Kind): boolean => kind === "CAPTION" || kind === "TRANSLATION";

/** Returns whether a job still needs to be polled before dependent work starts. */
const isActive = (job: GalleryScan | null): boolean =>
  job?.status === "PENDING" ||
  job?.status === "DISCOVERING" ||
  job?.status === "RUNNING" ||
  job?.status === "PAUSED";

/** Keeps the current phase and processed count readable in a compact table cell. */
const statusText = (job: GalleryScan | null, getLabel: (key: string) => string): string => {
  if (!job) return getLabel("moments.scan.notRun");
  const phase = getLabel(`moments.scan.status.${job.status.toLowerCase()}`);
  return job.totalItems === null ? phase : `${phase} · ${job.processedItems} / ${job.totalItems}`;
};

/** Merges jobs reported by the durable batch with previously fetched gallery jobs. */
const mergeBatchJobs = (current: Statuses, batch: GalleryScanBatch): Statuses => {
  const updated = { ...current };
  for (const step of batch.steps) {
    if (step.job) updated[step.kind] = step.job;
  }
  return updated;
};

/** Builds one valid batch request from the current row selections. */
const selectedBatchRequest = (selected: Flags, force: Flags) => ({
  media: selected.MEDIA,
  caption: selected.CAPTION,
  translation: selected.TRANSLATION,
  vector: selected.VECTOR,
  forceCaption: selected.CAPTION && force.CAPTION,
  forceTranslation: selected.TRANSLATION && force.TRANSLATION,
});

/** Shows a planned step, including a failure that has no job yet. */
const batchStatusText = (
  step: GalleryScanBatch["steps"][number] | undefined,
  job: GalleryScan | null,
  getLabel: (key: string) => string,
): string => {
  if (!step || step.job) return statusText(job, getLabel);
  const phase = step.status === "PLANNED" ? "pending" : step.status.toLowerCase();
  return getLabel(`moments.scan.status.${phase}`);
};

/** Renders the optional force switch for a scan kind. */
function ForceControl({
  kind,
  label,
  forced,
  running,
  onForce,
}: {
  kind: Kind;
  label: string;
  forced: boolean;
  running: boolean;
  onForce: (value: boolean) => void;
}): ReactElement {
  const { getLabel } = useLanguage();
  if (!supportsForce(kind))
    return (
      <Typography variant="body2" color="text.secondary">
        —
      </Typography>
    );
  return (
    <Switch
      checked={forced}
      onChange={(event) => onForce(event.target.checked)}
      slotProps={{
        input: { "aria-label": getLabel("moments.scan.forceKind").replace("{kind}", label) },
      }}
      disabled={running}
    />
  );
}

/** Renders a planned step or its live job in one gallery row. */
function ScanKindRow({
  kind,
  selected,
  forced,
  step,
  previousJob,
  running,
  onSelect,
  onForce,
  onCancel,
}: {
  kind: Kind;
  selected: boolean;
  forced: boolean;
  step: GalleryScanBatch["steps"][number] | undefined;
  previousJob: GalleryScan | null;
  running: boolean;
  onSelect: (value: boolean) => void;
  onForce: (value: boolean) => void;
  onCancel: () => void;
}): ReactElement {
  const { getLabel } = useLanguage();
  const label = getLabel(labels[kind]);
  const job = step ? step.job : previousJob;
  const state = batchStatusText(step, job, getLabel);
  const summary = step?.errorSummary ?? job?.errorSummary;
  return (
    <TableRow>
      <TableCell padding="checkbox">
        <Checkbox
          checked={selected}
          onChange={(event) => onSelect(event.target.checked)}
          inputProps={{
            "aria-label": getLabel("moments.scan.selectKind").replace("{kind}", label),
          }}
          disabled={running}
        />
      </TableCell>
      <TableCell>{label}</TableCell>
      <TableCell>
        <Stack direction="row" alignItems="center" spacing={0.5}>
          <Typography variant="body2">{state}</Typography>
          {isActive(job) && (
            <Tooltip title={getLabel("moments.scan.cancel")}>
              <IconButton
                size="small"
                aria-label={`${getLabel("moments.scan.cancel")} ${label}`}
                onClick={onCancel}
              >
                <CancelOutlinedIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          )}
        </Stack>
        {summary && (
          <Typography variant="caption" color="warning.main">
            {summary}
          </Typography>
        )}
      </TableCell>
      <TableCell>
        <ForceControl
          kind={kind}
          label={label}
          forced={forced}
          running={running}
          onForce={onForce}
        />
      </TableCell>
    </TableRow>
  );
}

/** Lets an owner select and run media jobs through one ordered submit action. */
// biome-ignore lint/complexity/noExcessiveLinesPerFunction: the table owns the selections and job lifecycle shown in its rows.
export function GalleryScanControls({
  galleryId,
  galleryType,
  open,
}: {
  galleryId: string;
  galleryType: "ALBUM" | "COLLECTION";
  open: boolean;
}): ReactElement {
  const { getLabel } = useLanguage();
  const availableKinds = useMemo(() => availableScanKinds(galleryType), [galleryType]);
  const [selected, setSelected] = useState<Flags>(allSelected);
  const [force, setForce] = useState<Flags>(noForce);
  const [statuses, setStatuses] = useState<Statuses>(noStatuses);
  const [batch, setBatch] = useState<GalleryScanBatch | null>(null);
  const [loading, setLoading] = useState(false);
  const [running, setRunning] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [complete, setComplete] = useState(false);
  const submitting = useRef(false);
  const submissionGeneration = useRef(0);

  useEffect(() => {
    if (!open) return;
    let active = true;
    setLoading(true);
    void Promise.all(availableKinds.map((kind) => latestGalleryScan(galleryId, kind)))
      .then((jobs) => {
        if (!active) return;
        setStatuses({
          ...noStatuses,
          ...Object.fromEntries(availableKinds.map((kind, index) => [kind, jobs[index]])),
        });
        setError(null);
      })
      .catch(() => {
        if (active) setError(getLabel("moments.scan.loadingStatusAll"));
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [availableKinds, galleryId, getLabel, open]);

  useEffect(() => {
    if (!open) return;
    let active = true;
    const generation = submissionGeneration.current;
    void latestGalleryScanBatch(galleryId)
      .then((latest) => {
        if (!active || generation !== submissionGeneration.current) return;
        setBatch(latest);
        setRunning(latest?.status === "READY");
      })
      .catch(() => {
        if (active) setError(getLabel("moments.scan.loadingStatusAll"));
      });
    return () => {
      active = false;
    };
  }, [galleryId, getLabel, open]);

  useEffect(() => {
    if (!open || batch?.status !== "READY") return;
    const recordUpdate = (next: GalleryScanBatch): void => {
      setBatch(next);
      setStatuses((current) => mergeBatchJobs(current, next));
      setRunning(next.status === "READY");
      setComplete(next.status === "COMPLETED");
      setError(next.status === "PARTIAL" ? getLabel("moments.scan.bulkFailed") : null);
    };
    const timer = window.setTimeout(() => {
      void getGalleryScanBatch(batch.id)
        .then(recordUpdate)
        .catch(() => setError(getLabel("moments.scan.refreshStatusAll")));
    }, 3000);
    return () => window.clearTimeout(timer);
  }, [batch, getLabel, open]);

  useEffect(() => {
    if (!open || batch?.status === "READY") return;
    const activeKinds = availableKinds.filter((kind) => isActive(statuses[kind]));
    if (activeKinds.length === 0) return;
    let active = true;
    const timer = window.setTimeout(() => {
      void Promise.all(activeKinds.map((kind) => getGalleryScan(statuses[kind]?.id ?? "")))
        .then((jobs) => {
          if (!active) return;
          setStatuses((current) => ({
            ...current,
            ...Object.fromEntries(activeKinds.map((kind, index) => [kind, jobs[index]])),
          }));
        })
        .catch(() => {
          if (active) setError(getLabel("moments.scan.refreshStatusAll"));
        });
    }, 3000);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [availableKinds, batch?.status, getLabel, open, statuses]);

  /** Updates a table row as its durable job progresses. */
  const showJob = (job: GalleryScan): void =>
    setStatuses((current) => ({ ...current, [job.kind]: job }));

  /** Submits the selected plan once; the server owns all later steps. */
  const runSelected = async (): Promise<void> => {
    if (submitting.current) return;
    submitting.current = true;
    submissionGeneration.current += 1;
    setRunning(true);
    setComplete(false);
    setError(null);
    try {
      const started = await startGalleryScanBatch(galleryId, selectedBatchRequest(selected, force));
      setBatch(started);
      setStatuses((current) => mergeBatchJobs(current, started));
    } catch {
      setRunning(false);
      setError(getLabel("moments.scan.bulkFailed"));
    } finally {
      submitting.current = false;
    }
  };

  /** Cancels one active job without cancelling the other selected rows. */
  const cancel = async (kind: Kind): Promise<void> => {
    const job = statuses[kind];
    if (!job || !isActive(job)) return;
    try {
      showJob(await cancelGalleryScan(job.id));
    } catch {
      setError(getLabel("moments.scan.cancelFailed").replace("{kind}", getLabel(labels[kind])));
    }
  };

  const selectedCount = availableKinds.filter((kind) => selected[kind]).length;
  const forceableKinds = availableKinds.filter(supportsForce);
  const forcedCount = forceableKinds.filter((kind) => force[kind]).length;
  return (
    <Stack spacing={2} data-testid="gallery-scan-controls">
      <Box sx={{ overflowX: "auto" }}>
        <Table size="small" aria-label={getLabel("moments.scan.bulkTable")}>
          <TableHead>
            <TableRow>
              <TableCell padding="checkbox">
                <Checkbox
                  checked={selectedCount === availableKinds.length}
                  indeterminate={selectedCount > 0 && selectedCount < availableKinds.length}
                  onChange={(event) =>
                    setSelected((current) => ({
                      ...current,
                      ...Object.fromEntries(
                        availableKinds.map((kind) => [kind, event.target.checked]),
                      ),
                    }))
                  }
                  inputProps={{ "aria-label": getLabel("moments.scan.selectAll") }}
                  disabled={running}
                />
              </TableCell>
              <TableCell>{getLabel("moments.scan.type")}</TableCell>
              <TableCell>{getLabel("moments.scan.currentStatus")}</TableCell>
              <TableCell>
                <Stack direction="row" alignItems="center" spacing={0.5}>
                  <Switch
                    checked={forcedCount === forceableKinds.length}
                    onChange={(event) =>
                      setForce({
                        ...noForce,
                        CAPTION: event.target.checked,
                        TRANSLATION: event.target.checked,
                      })
                    }
                    slotProps={{ input: { "aria-label": getLabel("moments.scan.forceAll") } }}
                    disabled={running}
                  />
                  <Typography variant="body2">{getLabel("moments.scan.force")}</Typography>
                </Stack>
              </TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {availableKinds.map((kind) => (
              <ScanKindRow
                key={kind}
                kind={kind}
                selected={selected[kind]}
                forced={force[kind]}
                step={batch?.steps.find((item) => item.kind === kind)}
                previousJob={statuses[kind]}
                running={running}
                onSelect={(value) => setSelected((current) => ({ ...current, [kind]: value }))}
                onForce={(value) => setForce((current) => ({ ...current, [kind]: value }))}
                onCancel={() => void cancel(kind)}
              />
            ))}
          </TableBody>
        </Table>
      </Box>
      <Button
        onClick={() => void runSelected()}
        disabled={loading || running || selectedCount === 0}
        sx={{ alignSelf: "start" }}
      >
        {running ? getLabel("moments.scan.runningSelected") : getLabel("moments.scan.runSelected")}
      </Button>
      {complete && <Alert severity="success">{getLabel("moments.scan.bulkCompleted")}</Alert>}
      {error && <Alert severity="error">{error}</Alert>}
    </Stack>
  );
}
