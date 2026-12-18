import { useLanguage } from "@lite-nas/language";
import Alert from "@mui/material/Alert";
import FormControlLabel from "@mui/material/FormControlLabel";
import Stack from "@mui/material/Stack";
import Switch from "@mui/material/Switch";
import Typography from "@mui/material/Typography";
import { type ReactElement, useEffect, useState } from "react";
import { loadApplicationSettings, updateApplicationSetting } from "./api";
import type { ApplicationSetting } from "./schemas";

const saveFailureLabel = (error: unknown) =>
  error instanceof Error && error.message === "503" ? "retrying" : "saveFailed";

export const AuxiliaryServicesSettings = ({
  models = false,
}: {
  models?: boolean;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const [settings, setSettings] = useState<ApplicationSetting[]>([]);
  const [busy, setBusy] = useState(true);
  const [feedback, setFeedback] = useState<"loadFailed" | "saveFailed" | "retrying" | null>(null);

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
      setFeedback(saveFailureLabel(error));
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
      {busy && settings.length === 0 && (
        <Typography role="status">{getLabel("moments.auxiliary.loading")}</Typography>
      )}
      {feedback && (
        <Alert severity={feedback === "retrying" ? "warning" : "error"}>
          {getLabel(`moments.auxiliary.${feedback}`)}
        </Alert>
      )}
      {settings
        .filter(({ name }) => (name !== "media.processor") === models)
        .map((setting) => (
          <ServiceModeField
            key={setting.name}
            setting={setting}
            busy={busy}
            onChange={changeMode}
          />
        ))}
    </Stack>
  );
};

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
