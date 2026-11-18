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
  latestGalleryScan,
  listActiveGalleryScans,
  startCaptionScan,
  startGalleryScan,
  startTranslationScan,
  startVectorScan,
} from "./moments-data";
import type { GalleryScan } from "./schemas";

/** Dependency order for a selected batch of gallery jobs. */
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

/** A completed active job satisfies a selected step unless a fresh pass is required. */
const canReuseCompleted = (kind: Kind, force: boolean): boolean => kind !== "VECTOR" && !force;

/** Returns whether a job still needs to be polled before dependent work starts. */
const isActive = (job: GalleryScan | null): boolean =>
  job?.status === "PENDING" || job?.status === "DISCOVERING" || job?.status === "RUNNING";

/** Starts one validated existing API action for the selected job kind. */
const start = (galleryId: string, kind: Kind, force: boolean): Promise<GalleryScan> => {
  if (kind === "CAPTION") return startCaptionScan(galleryId, force);
  if (kind === "TRANSLATION") return startTranslationScan(galleryId, force);
  if (kind === "VECTOR") return startVectorScan(galleryId);
  return startGalleryScan(galleryId);
};

/** Spaces status reads while the backend job remains active. */
const pollDelay = (): Promise<void> => new Promise((resolve) => window.setTimeout(resolve, 3000));

/** Keeps the current phase and processed count readable in a compact table cell. */
const statusText = (job: GalleryScan | null, getLabel: (key: string) => string): string => {
  if (!job) return getLabel("moments.scan.notRun");
  const phase = getLabel(`moments.scan.status.${job.status.toLowerCase()}`);
  return job.totalItems === null ? phase : `${phase} · ${job.processedItems} / ${job.totalItems}`;
};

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
  const [loading, setLoading] = useState(false);
  const [running, setRunning] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [complete, setComplete] = useState(false);
  const submitting = useRef(false);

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
    if (!open || running) return;
    const activeKinds = availableKinds.filter((kind) => isActive(statuses[kind]));
    if (activeKinds.length === 0) return;
    let active = true;
    const timer = window.setTimeout(() => {
      void Promise.all(activeKinds.map((kind) => getGalleryScan(statuses[kind]?.id ?? "")))
        .then((jobs) => {
          if (!active) return;
          setStatuses((current) => {
            const next = { ...current };
            activeKinds.forEach((kind, index) => {
              next[kind] = jobs[index];
            });
            return next;
          });
        })
        .catch(() => {
          if (active) setError(getLabel("moments.scan.refreshStatusAll"));
        });
    }, 3000);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [availableKinds, getLabel, open, running, statuses]);

  /** Updates a table row as its durable job progresses. */
  const showJob = (job: GalleryScan): void =>
    setStatuses((current) => ({ ...current, [job.kind]: job }));

  /** Waits for one exact job to finish before starting another kind. */
  const waitForJob = async (job: GalleryScan): Promise<GalleryScan> => {
    let current = job;
    showJob(current);
    while (isActive(current)) {
      await pollDelay();
      current = await getGalleryScan(current.id);
      showJob(current);
    }
    return current;
  };

  /** Requires one exact job to finish successfully before the next step. */
  const requireCompleted = async (job: GalleryScan): Promise<void> => {
    const result = await waitForJob(job);
    if (result.status !== "COMPLETED") throw new Error("Selected job did not complete");
  };

  /** Waits for an existing job and reports whether it satisfies this row. */
  const reuseActiveJob = async (kind: Kind): Promise<boolean> => {
    const previous = await latestGalleryScan(galleryId, kind);
    if (!previous || !isActive(previous)) return false;
    await requireCompleted(previous);
    return canReuseCompleted(kind, force[kind]);
  };

  /** Resolves a job that appeared between the latest-status read and submission. */
  const waitForCompetingJob = async (kind: Kind, originalError: unknown): Promise<boolean> => {
    const competing = await latestGalleryScan(galleryId, kind);
    if (competing && isActive(competing)) {
      await requireCompleted(competing);
      return canReuseCompleted(kind, force[kind]);
    }
    const other = (await listActiveGalleryScans()).find(
      (item) => item.scan.galleryId === galleryId,
    );
    if (!other) throw originalError;
    await waitForJob(other.scan);
    return false;
  };

  /** Returns a started job, a satisfied row, or a signal to retry. */
  const tryStart = async (kind: Kind): Promise<GalleryScan | null | undefined> => {
    try {
      return await start(galleryId, kind, force[kind]);
    } catch (error) {
      return (await waitForCompetingJob(kind, error)) ? null : undefined;
    }
  };

  /** Completes a started pass or reports that another attempt is needed. */
  const finishAttempt = async (job: GalleryScan | null | undefined): Promise<boolean> => {
    if (job === undefined) return false;
    if (job) await requireCompleted(job);
    return true;
  };

  /** Starts a pass, retrying after a concurrent automatic pass where needed. */
  const startExplicit = async (kind: Kind): Promise<void> => {
    for (let attempt = 0; attempt < 5; attempt += 1) {
      if (await finishAttempt(await tryStart(kind))) return;
    }
    throw new Error("Selected job could not start after competing work");
  };

  /** Reuses an active job where possible, then runs any required explicit pass. */
  const runKind = async (kind: Kind): Promise<void> => {
    if (await reuseActiveJob(kind)) return;
    await startExplicit(kind);
  };

  /** Runs only the checked rows in the fixed dependency order. */
  const runSequence = async (): Promise<void> => {
    for (const kind of availableKinds.filter((kind) => selected[kind])) await runKind(kind);
  };

  /** Runs selected jobs in order and stops on incomplete source data. */
  const runSelected = async (): Promise<void> => {
    if (submitting.current) return;
    submitting.current = true;
    setRunning(true);
    setComplete(false);
    setError(null);
    try {
      await runSequence();
      setComplete(true);
    } catch {
      setError(getLabel("moments.scan.bulkFailed"));
    } finally {
      submitting.current = false;
      setRunning(false);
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
            {availableKinds.map((kind) => {
              const label = getLabel(labels[kind]);
              const job = statuses[kind];
              return (
                <TableRow key={kind}>
                  <TableCell padding="checkbox">
                    <Checkbox
                      checked={selected[kind]}
                      onChange={(event) =>
                        setSelected((current) => ({ ...current, [kind]: event.target.checked }))
                      }
                      inputProps={{
                        "aria-label": getLabel("moments.scan.selectKind").replace("{kind}", label),
                      }}
                      disabled={running}
                    />
                  </TableCell>
                  <TableCell>{label}</TableCell>
                  <TableCell>
                    <Stack direction="row" alignItems="center" spacing={0.5}>
                      <Typography variant="body2">{statusText(job, getLabel)}</Typography>
                      {isActive(job) && (
                        <Tooltip title={getLabel("moments.scan.cancel")}>
                          <IconButton
                            size="small"
                            aria-label={`${getLabel("moments.scan.cancel")} ${label}`}
                            onClick={() => void cancel(kind)}
                          >
                            <CancelOutlinedIcon fontSize="small" />
                          </IconButton>
                        </Tooltip>
                      )}
                    </Stack>
                    {job?.errorSummary && (
                      <Typography variant="caption" color="warning.main">
                        {job.errorSummary}
                      </Typography>
                    )}
                  </TableCell>
                  <TableCell>
                    {supportsForce(kind) ? (
                      <Switch
                        checked={force[kind]}
                        onChange={(event) =>
                          setForce((current) => ({ ...current, [kind]: event.target.checked }))
                        }
                        slotProps={{
                          input: {
                            "aria-label": getLabel("moments.scan.forceKind").replace(
                              "{kind}",
                              label,
                            ),
                          },
                        }}
                        disabled={running}
                      />
                    ) : (
                      <Typography variant="body2" color="text.secondary">
                        —
                      </Typography>
                    )}
                  </TableCell>
                </TableRow>
              );
            })}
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
