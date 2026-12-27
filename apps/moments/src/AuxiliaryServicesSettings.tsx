import { ConfirmActionDialog } from "@lite-nas/dialogs";
import { useLanguage } from "@lite-nas/language";
import Alert from "@mui/material/Alert";
import Button from "@mui/material/Button";
import FormControlLabel from "@mui/material/FormControlLabel";
import Stack from "@mui/material/Stack";
import Switch from "@mui/material/Switch";
import Typography from "@mui/material/Typography";
import { type ReactElement, useEffect, useState } from "react";
import {
  cleanupAIMetadata,
  loadApplicationSettings,
  startAIModels,
  updateApplicationSetting,
} from "./api";
import type { ApplicationSetting } from "./schemas";

const saveFailureLabel = (
  error: unknown,
  name: ApplicationSetting["name"],
): "saveFailed" | "retrying" | "serviceActionFailed" => {
  if (!(error instanceof Error) || error.message !== "503") return "saveFailed";
  return ["ai.captions", "ai.vectors", "ai.translate"].includes(name)
    ? "serviceActionFailed"
    : "retrying";
};

export const AuxiliaryServicesSettings = ({
  models = false,
}: {
  models?: boolean;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const [settings, setSettings] = useState<ApplicationSetting[]>([]);
  const [busy, setBusy] = useState(true);
  const [feedback, setFeedback] = useState<
    "loadFailed" | "saveFailed" | "retrying" | "serviceActionFailed" | null
  >(null);

  useEffect(() => {
    const controller = new AbortController();
    void loadApplicationSettings(controller.signal)
      .then(setSettings)
      .catch(() => {
        if (!controller.signal.aborted) setFeedback("loadFailed");
      })
      .finally(() => {
        if (!controller.signal.aborted) setBusy(false);
      });
    return () => controller.abort();
  }, []);

  const changeMode = async (name: ApplicationSetting["name"], value: string): Promise<void> => {
    setBusy(true);
    setFeedback(null);
    try {
      const updated = await updateApplicationSetting(name, value);
      setSettings((current) =>
        current.map((setting) => (setting.name === name ? updated : setting)),
      );
    } catch (error) {
      setFeedback(saveFailureLabel(error, name));
      await loadApplicationSettings().then(setSettings, () => undefined);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Stack spacing={2} data-testid="moments-auxiliary-services-settings" aria-busy={busy}>
      <Typography variant="h5">
        {getLabel(models ? "moments.auxiliary.aiTitle" : "moments.auxiliary.title")}
      </Typography>
      <Typography color="text.secondary">{getLabel("moments.auxiliary.hint")}</Typography>
      {models && (
        <>
          <AIStartAction disabled={busy} />
          <AIMetadataCleanupAction disabled={busy} />
        </>
      )}
      {busy && settings.length === 0 && (
        <Typography role="status">{getLabel("moments.auxiliary.loading")}</Typography>
      )}
      {feedback && (
        <Alert severity={feedback === "retrying" ? "warning" : "error"}>
          {getLabel(`moments.auxiliary.${feedback}`)}
        </Alert>
      )}
      <ServiceModeList settings={settings} models={models} busy={busy} onChange={changeMode} />
    </Stack>
  );
};

/** Renders the settings that belong to the selected auxiliary-service section. */
function ServiceModeList({
  settings,
  models,
  busy,
  onChange,
}: {
  settings: ApplicationSetting[];
  models: boolean;
  busy: boolean;
  onChange: (name: ApplicationSetting["name"], value: string) => Promise<void>;
}): ReactElement {
  return (
    <>
      {settings
        .filter(({ name }) => (name !== "media.processor") === models)
        .map((setting) => (
          <ServiceModeField key={setting.name} setting={setting} busy={busy} onChange={onChange} />
        ))}
    </>
  );
}

/** Starts enabled AI models on administrator request without changing saved settings. */
function AIStartAction({ disabled }: { disabled: boolean }): ReactElement {
  const { getLabel } = useLanguage();
  const [starting, setStarting] = useState(false);
  const [result, setResult] = useState<"started" | "none" | "failed" | null>(null);

  const start = async (): Promise<void> => {
    setStarting(true);
    setResult(null);
    try {
      const started = await startAIModels();
      setResult(started.length > 0 ? "started" : "none");
    } catch {
      setResult("failed");
    } finally {
      setStarting(false);
    }
  };

  return (
    <Stack spacing={1}>
      <Typography color="text.secondary">{getLabel("moments.auxiliary.aiStartHint")}</Typography>
      <Button disabled={disabled || starting} onClick={() => void start()} variant="contained">
        {getLabel(starting ? "moments.auxiliary.startingAI" : "moments.auxiliary.startAI")}
      </Button>
      {result && <AIStartFeedback result={result} />}
    </Stack>
  );
}

/** Reports whether enabled AI services started, none were enabled, or the action failed. */
function AIStartFeedback({ result }: { result: "started" | "none" | "failed" }): ReactElement {
  const { getLabel } = useLanguage();
  if (result === "started")
    return <Alert severity="success">{getLabel("moments.auxiliary.aiStarted")}</Alert>;
  if (result === "none")
    return <Alert severity="info">{getLabel("moments.auxiliary.noAIEnabled")}</Alert>;
  return <Alert severity="error">{getLabel("moments.auxiliary.startFailed")}</Alert>;
}

/** Confirms and reports removal of all stored model-generated metadata. */
function AIMetadataCleanupAction({ disabled }: { disabled: boolean }): ReactElement {
  const { getLabel } = useLanguage();
  const [open, setOpen] = useState(false);
  const [deleted, setDeleted] = useState<number | null>(null);

  const clean = async (): Promise<void> => {
    try {
      setDeleted(await cleanupAIMetadata());
    } catch {
      throw new Error(getLabel("moments.auxiliary.cleanupFailed"));
    }
  };

  return (
    <>
      <Button color="error" disabled={disabled} onClick={() => setOpen(true)} variant="outlined">
        {getLabel("moments.auxiliary.cleanupAI")}
      </Button>
      {deleted !== null && (
        <Alert severity="success">
          {getLabel("moments.auxiliary.cleanupSuccess").replace("{count}", String(deleted))}
        </Alert>
      )}
      <ConfirmActionDialog
        open={open}
        title={getLabel("moments.auxiliary.cleanupTitle")}
        description={getLabel("moments.auxiliary.cleanupDescription")}
        confirmLabel={getLabel("moments.auxiliary.cleanupAI")}
        confirmColor="error"
        onClose={() => setOpen(false)}
        onConfirm={clean}
      />
    </>
  );
}

/** Renders a global AI policy or service switch using its setting-specific value contract. */
const ServiceModeField = ({
  setting: { name, value },
  busy,
  onChange,
}: {
  setting: ApplicationSetting;
  busy: boolean;
  onChange: (name: ApplicationSetting["name"], value: string) => Promise<void>;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const offload = name === "ai.offload" || name === "ai.singleBackgroundModel";
  const hint = `${name.split(".")[1]}Hint`;
  return (
    <Stack>
      <FormControlLabel
        label={getLabel(`moments.auxiliary.${name.split(".")[1]}`)}
        control={
          <Switch
            checked={value === (offload ? "true" : "local")}
            slotProps={{
              input: {
                role: "switch",
                "aria-describedby": offload ? `moments-${name}-hint` : undefined,
              },
            }}
            disabled={busy}
            onChange={(_, enabled) => {
              const serviceMode = enabled ? "local" : "disabled";
              void onChange(name, offload ? String(enabled) : serviceMode);
            }}
          />
        }
      />
      {offload && (
        <Typography id={`moments-${name}-hint`} variant="body2" color="text.secondary">
          {getLabel(`moments.auxiliary.${hint}`)}
        </Typography>
      )}
    </Stack>
  );
};
