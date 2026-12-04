import { useApi } from "@hooks/useApi";
import { useLanguage } from "@lite-nas/language";
import {
  Alert,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  MenuItem,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import { type FormEvent, type ReactElement, useId, useState } from "react";
import { z } from "zod";

const maxFileBytes = 128 * 1024;
const candidateSchema = z.object({
  success: z.literal(true),
  data: z.object({ config: z.string().min(1), notes: z.array(z.string()) }),
});
const errorSchema = z.object({ detail: z.string().min(1) });

type Candidate = z.infer<typeof candidateSchema>["data"];

type ImportResult = { candidate?: Candidate; error?: string; detail?: string };

/** Reads the legacy files and returns a candidate or the gateway's validation message. */
async function requestCandidate(
  post: ReturnType<typeof useApi>["post"],
  form: FormData,
  exportsFile: File,
  settingsFile: File,
): Promise<ImportResult> {
  const [exports, nfsConfig] = await Promise.all([exportsFile.text(), settingsFile.text()]);
  const response = await post("/api/sharing/nfs/import", {
    bind_address: String(form.get("bind_address") ?? "").trim(),
    exports_format: String(form.get("exports_format") ?? ""),
    exports,
    nfs_conf: nfsConfig,
  }).execute();
  const payload: unknown = await response.json();
  if (response.ok) return { candidate: candidateSchema.parse(payload).data };
  const problem = errorSchema.safeParse(payload);
  return problem.success ? { detail: problem.data.detail } : { error: "sharing.nfsImportFailed" };
}

/** Tracks legacy files and submits a conversion request. */
function useNfsImport() {
  const { post } = useApi();
  const [exportsFile, setExportsFile] = useState<File>();
  const [settingsFile, setSettingsFile] = useState<File>();
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<ImportResult>({});

  const submit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault();
    if (!exportsFile || !settingsFile) {
      setResult({ error: "sharing.nfsImportRequiresFiles" });
      return;
    }
    if (Math.max(exportsFile.size, settingsFile.size) > maxFileBytes) {
      setResult({ error: "sharing.nfsImportFileTooLarge" });
      return;
    }
    const form = new FormData(event.currentTarget);
    setBusy(true);
    setResult({});
    await requestCandidate(post, form, exportsFile, settingsFile)
      .then(setResult)
      .catch(() => setResult({ error: "sharing.nfsImportFailed" }))
      .finally(() => setBusy(false));
  };

  const reset = () => setResult({});
  return { busy, result, submit, reset, setExportsFile, setSettingsFile };
}

/** Downloads the exact candidate text displayed in the review field. */
function downloadCandidate(config: string): void {
  const url = URL.createObjectURL(new Blob([config], { type: "text/plain;charset=utf-8" }));
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = "ganesha.migrated.conf";
  anchor.click();
  URL.revokeObjectURL(url);
}

/** Selects one of the two required legacy files. */
function NfsImportFile({
  name,
  disabled,
  onFile,
}: {
  name: "exports" | "nfs_conf";
  disabled: boolean;
  onFile: (file?: File) => void;
}): ReactElement {
  const { getLabel } = useLanguage();
  const settings = name === "nfs_conf";
  return (
    <TextField
      name={name}
      type="file"
      onChange={(event) => onFile((event.target as HTMLInputElement).files?.[0])}
      required
      disabled={disabled}
      label={getLabel(settings ? "sharing.nfsImportSettings" : "sharing.nfsImportExports")}
      slotProps={{ inputLabel: { shrink: true } }}
      helperText={settings ? getLabel("sharing.nfsImportSettingsHint") : undefined}
      data-testid={settings ? "nfs-import-settings" : "nfs-import-exports"}
    />
  );
}

/** Collects the conversion options and both source files. */
function NfsImportFields({
  busy,
  onExports,
  onSettings,
}: {
  busy: boolean;
  onExports: (file?: File) => void;
  onSettings: (file?: File) => void;
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <>
      <TextField
        name="bind_address"
        disabled={busy}
        label={getLabel("sharing.nfsImportBind")}
        helperText={getLabel("sharing.nfsImportBindHint")}
        data-testid="nfs-import-bind"
      />
      <TextField
        name="exports_format"
        select
        defaultValue="file"
        disabled={busy}
        label={getLabel("sharing.nfsImportFormat")}
        data-testid="nfs-import-format"
      >
        <MenuItem value="file">/etc/exports</MenuItem>
        <MenuItem value="active">exportfs -v</MenuItem>
      </TextField>
      <NfsImportFile name="exports" disabled={busy} onFile={onExports} />
      <NfsImportFile name="nfs_conf" disabled={busy} onFile={onSettings} />
    </>
  );
}

/** Shows the generated configuration and conversion notes. */
function NfsImportPreview({ candidate }: { candidate: Candidate }): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <>
      <TextField
        multiline
        minRows={8}
        maxRows={14}
        fullWidth
        value={candidate.config}
        label={getLabel("sharing.nfsImportCandidate")}
        slotProps={{ input: { readOnly: true } }}
        sx={{ "& textarea": { fontFamily: "monospace" } }}
        data-testid="nfs-import-candidate"
      />
      <Alert severity="info" data-testid="nfs-import-notes">
        <ul>
          {candidate.notes.map((note) => (
            <li key={note}>{note}</li>
          ))}
        </ul>
      </Alert>
    </>
  );
}

/** Displays a local validation message or the gateway's error detail. */
function NfsImportError({ result }: { result: ImportResult }): ReactElement | null {
  const { getLabel } = useLanguage();
  const error = result.detail ?? (result.error ? getLabel(result.error) : "");
  return error ? <Alert severity="error">{error}</Alert> : null;
}

/** Converts uploaded legacy NFS files and previews the candidate without applying it. */
export const NFSImportDialog = ({ onClose }: { onClose: () => void }): ReactElement => {
  const { getLabel } = useLanguage();
  const titleId = useId();
  const { busy, result, submit, reset, setExportsFile, setSettingsFile } = useNfsImport();
  const { candidate } = result;
  return (
    <Dialog
      open
      fullWidth
      maxWidth="md"
      onClose={busy ? undefined : onClose}
      aria-labelledby={titleId}
    >
      <form onSubmit={(event) => void submit(event)} onChange={reset} data-testid="nfs-import-form">
        <DialogTitle id={titleId}>{getLabel("sharing.nfsImportTitle")}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <Typography>{getLabel("sharing.nfsImportHelp")}</Typography>
            <NfsImportError result={result} />
            <NfsImportFields busy={busy} onExports={setExportsFile} onSettings={setSettingsFile} />
            {candidate && <NfsImportPreview candidate={candidate} />}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose} disabled={busy}>
            {getLabel("sharing.close")}
          </Button>
          {candidate && (
            <Button
              onClick={() => downloadCandidate(candidate.config)}
              disabled={busy}
              data-testid="nfs-import-download"
            >
              {getLabel("sharing.nfsImportDownload")}
            </Button>
          )}
          <Button
            type="submit"
            variant="contained"
            disabled={busy}
            data-testid="nfs-import-generate"
          >
            {getLabel("sharing.nfsImportGenerate")}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};
