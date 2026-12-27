import { type Language, useLanguage } from "@lite-nas/language";
import Alert from "@mui/material/Alert";
import Button from "@mui/material/Button";
import Slider from "@mui/material/Slider";
import Stack from "@mui/material/Stack";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { type Dispatch, type ReactElement, type SetStateAction, useEffect, useState } from "react";
import { loadSearchCalibration, saveSearchCalibration } from "./api";
import { listGalleries } from "./moments-data";
import type { GalleryRecord, MatchingMedia } from "./schemas";

/** Loads and saves the administrator's shared similarity threshold. */
function useCalibrationSettings(setError: Dispatch<SetStateAction<string>>) {
  const [threshold, setThreshold] = useState(0.75);
  const [calibrated, setCalibrated] = useState(false);
  const [ready, setReady] = useState(false);
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    void loadSearchCalibration(controller.signal)
      .then((value) => {
        setThreshold(value.threshold);
        setCalibrated(value.calibrated);
        setReady(true);
      })
      .catch(() => {
        if (!controller.signal.aborted) setError("loadFailed");
      });
    return () => controller.abort();
  }, [setError]);
  const save = async (): Promise<void> => {
    setSaving(true);
    setError("");
    try {
      const result = await saveSearchCalibration(threshold);
      setThreshold(result.threshold);
      setCalibrated(result.calibrated);
    } catch {
      setError("saveFailed");
    } finally {
      setSaving(false);
    }
  };
  return { threshold, setThreshold, calibrated, ready, saving, save };
}

/** Runs an unsaved threshold against the current query for administrator review. */
function useCalibrationPreview(
  threshold: number,
  language: Language,
  setError: Dispatch<SetStateAction<string>>,
) {
  const [query, setQuery] = useState("");
  const [galleries, setGalleries] = useState<GalleryRecord[]>([]);
  const [photos, setPhotos] = useState<MatchingMedia[]>([]);
  const [busy, setBusy] = useState(false);
  const [previewed, setPreviewed] = useState(false);
  const [incomplete, setIncomplete] = useState(false);
  const preview = async (): Promise<void> => {
    setBusy(true);
    setError("");
    try {
      const result = await listGalleries(
        1,
        undefined,
        { q: query.trim() },
        {
          searchMode: "semantic",
          searchThreshold: threshold,
          includeLiteral: true,
          lang: language,
        },
      );
      setGalleries(result.items);
      setPhotos(result.matchingMedia?.items ?? []);
      setIncomplete(result.semanticIncomplete ?? false);
      setPreviewed(true);
    } catch {
      setError("searchFailed");
    } finally {
      setBusy(false);
    }
  };
  return { query, setQuery, galleries, photos, busy, previewed, incomplete, preview };
}

/** Shows the current calibration status and any request failure. */
function CalibrationAlerts({
  ready,
  calibrated,
  error,
}: {
  ready: boolean;
  calibrated: boolean;
  error: string;
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <>
      {ready && !calibrated && (
        <Alert severity="warning">{getLabel("moments.searchCalibration.provisional")}</Alert>
      )}
      {error && <Alert severity="error">{getLabel(`moments.searchCalibration.${error}`)}</Alert>}
    </>
  );
}

/** Edits the threshold while respecting loading and request state. */
function ThresholdSlider({
  threshold,
  disabled,
  onChange,
}: {
  threshold: number;
  disabled: boolean;
  onChange: Dispatch<SetStateAction<number>>;
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <>
      <Typography id="search-threshold-label">
        {getLabel("moments.searchCalibration.threshold")}: {threshold.toFixed(2)}
      </Typography>
      <Slider
        aria-labelledby="search-threshold-label"
        value={threshold}
        min={-1}
        max={1}
        step={0.01}
        disabled={disabled}
        onChange={(_, value) => {
          if (typeof value === "number") onChange(value);
        }}
      />
    </>
  );
}

/** Runs previews or saves while preventing concurrent calibration requests. */
function CalibrationActions({
  ready,
  busy,
  query,
  preview,
  save,
}: {
  ready: boolean;
  busy: boolean;
  query: string;
  preview: () => Promise<void>;
  save: () => Promise<void>;
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Stack direction="row" spacing={1}>
      <Button disabled={!ready || busy || !query.trim()} onClick={() => void preview()}>
        {getLabel("moments.searchCalibration.preview")}
      </Button>
      <Button disabled={!ready || busy} variant="contained" onClick={() => void save()}>
        {getLabel("moments.searchCalibration.save")}
      </Button>
    </Stack>
  );
}

/** Displays the matches returned by the most recent calibration preview. */
function CalibrationPreview({
  galleries,
  photos,
}: {
  galleries: GalleryRecord[];
  photos: MatchingMedia[];
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Stack spacing={1}>
      <Typography>{getLabel("moments.searchCalibration.previewHint")}</Typography>
      {galleries.map((gallery) => (
        <Typography key={gallery.id}>{gallery.name}</Typography>
      ))}
      {photos.map((photo) => (
        <Typography key={photo.path}>{photo.caption || photo.path}</Typography>
      ))}
      {!galleries.length && !photos.length && (
        <Typography>{getLabel("moments.searchCalibration.noRelated")}</Typography>
      )}
    </Stack>
  );
}

/** Allows administrators to preview and save the shared E5 similarity cutoff. */
export function SearchCalibration(): ReactElement {
  const { getLabel, language } = useLanguage();
  const [error, setError] = useState("");
  const settings = useCalibrationSettings(setError);
  const preview = useCalibrationPreview(settings.threshold, language, setError);
  const busy = settings.saving || preview.busy;
  return (
    <Stack spacing={2} data-testid="moments-search-calibration">
      <Typography variant="h5">{getLabel("moments.searchCalibration.title")}</Typography>
      <Typography>{getLabel("moments.searchCalibration.description")}</Typography>
      <CalibrationAlerts ready={settings.ready} calibrated={settings.calibrated} error={error} />
      <ThresholdSlider
        threshold={settings.threshold}
        disabled={!settings.ready || busy}
        onChange={settings.setThreshold}
      />
      <TextField
        label={getLabel("moments.searchCalibration.previewQuery")}
        value={preview.query}
        inputProps={{ maxLength: 160 }}
        onChange={(event) => preview.setQuery(event.target.value)}
      />
      <CalibrationActions
        ready={settings.ready}
        busy={busy}
        query={preview.query}
        preview={preview.preview}
        save={settings.save}
      />
      {preview.incomplete && (
        <Alert severity="warning">{getLabel("moments.searchCalibration.incomplete")}</Alert>
      )}
      {preview.previewed && (
        <CalibrationPreview galleries={preview.galleries} photos={preview.photos} />
      )}
    </Stack>
  );
}
