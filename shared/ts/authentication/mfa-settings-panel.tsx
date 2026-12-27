import { useLanguage } from "@lite-nas/language";
import Alert from "@mui/material/Alert";
import Button from "@mui/material/Button";
import Stack from "@mui/material/Stack";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { type FormEvent, type ReactElement, useEffect, useState } from "react";
import { z } from "zod";

const inputSchema = z.discriminatedUnion("action", [
  z.object({ action: z.literal("status") }),
  z.object({
    action: z.literal("start"),
    password: z.string().min(1).max(4096),
  }),
  z.object({
    action: z.enum(["confirm", "disable"]),
    password: z.string().min(1).max(4096),
    code: z.string().regex(/^[0-9]{6}$/),
  }),
]);

const resultSchema = z.object({
  status: z.enum(["authenticated", "denied"]),
  enabled: z.boolean(),
  key: z
    .string()
    .regex(/^[A-Z2-7]{32}$/)
    .optional(),
});

type MFAInput = z.input<typeof inputSchema>;
type MFAResult = z.output<typeof resultSchema>;
type MFAAction = "start" | "confirm" | "disable";
type MFASettingsProps = {
  endpoint: string;
  refreshSession: () => Promise<boolean>;
};

const buttonLabel = {
  start: "common.mfaStart",
  confirm: "common.mfaEnable",
  disable: "common.mfaDisable",
} as const;

/** Sends a validated MFA operation to the app's same-origin authenticated endpoint. */
const sendMFARequest = async (
  { endpoint, refreshSession }: MFASettingsProps,
  operation: MFAInput,
): Promise<MFAResult> => {
  const request: RequestInit = {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(inputSchema.parse(operation)),
  };
  let response = await fetch(endpoint, request);
  if (response.status === 401 && (await refreshSession()))
    response = await fetch(endpoint, request);
  if (!response.ok) throw new Error("MFA request failed");
  const result = resultSchema.parse(await response.json());
  if (result.status !== "authenticated") throw new Error("MFA verification failed");
  return result;
};

/** Chooses the next action from the current status and any pending setup. */
const nextAction = (settings: MFAResult): MFAAction => {
  if (settings.enabled) return "disable";
  return settings.key ? "confirm" : "start";
};

/** Loads and updates the cookie-authenticated user's MFA settings. */
const useMFASettings = ({ endpoint, refreshSession }: MFASettingsProps) => {
  const [settings, setSettings] = useState<MFAResult>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let current = true;
    void sendMFARequest({ endpoint, refreshSession }, { action: "status" }).then(
      (result) => {
        if (current) setSettings(result);
      },
      () => {
        if (current) setFailed(true);
      },
    );
    return () => {
      current = false;
    };
  }, [endpoint, refreshSession]);

  const submit = async (operation: MFAInput): Promise<void> => {
    setBusy(true);
    setFailed(false);
    try {
      setSettings(await sendMFARequest({ endpoint, refreshSession }, operation));
    } catch {
      setFailed(true);
    } finally {
      setBusy(false);
    }
  };

  const cancel = (): void => {
    setSettings((current) => current && { status: current.status, enabled: current.enabled });
    setFailed(false);
  };
  return { settings, busy, failed, submit, cancel };
};

/** Shows the current user's MFA status and handles enrollment or removal. */
export const MFASettingsPanel = (props: MFASettingsProps): ReactElement => {
  const { getLabel } = useLanguage();
  const { settings, busy, failed, submit, cancel } = useMFASettings(props);
  return (
    <Stack spacing={2} data-testid="mfa-settings">
      <Typography variant="h6">{getLabel("common.mfaTitle")}</Typography>
      {failed && <Alert severity="error">{getLabel("common.mfaSettingsFailed")}</Alert>}
      {settings && (
        <Stack spacing={2}>
          <Typography color="text.secondary">
            {getLabel(settings.enabled ? "common.mfaEnabled" : "common.mfaDisabled")}
          </Typography>
          {settings.key && <SetupKey setupKey={settings.key} cancel={cancel} busy={busy} />}
          <MFAForm action={nextAction(settings)} busy={busy} onSubmit={submit} />
        </Stack>
      )}
    </Stack>
  );
};

/** Shows the key for manual time-based account setup in the authenticator. */
const SetupKey = ({
  setupKey,
  cancel,
  busy,
}: {
  setupKey: string;
  cancel: () => void;
  busy: boolean;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack spacing={1}>
      <Typography>{getLabel("common.mfaSetupHelp")}</Typography>
      <Typography
        component="code"
        data-testid="mfa-setup-key"
        sx={{ overflowWrap: "anywhere", userSelect: "all" }}
      >
        {setupKey}
      </Typography>
      <Button type="button" onClick={cancel} disabled={busy}>
        {getLabel("common.cancel")}
      </Button>
    </Stack>
  );
};

/** Collects fresh credentials for the selected settings action. */
const MFAForm = ({
  action,
  busy,
  onSubmit,
}: {
  action: MFAAction;
  busy: boolean;
  onSubmit: (input: MFAInput) => Promise<void>;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const submit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault();
    await onSubmit(action === "start" ? { action, password } : { action, password, code });
    setPassword("");
    setCode("");
  };
  return (
    <Stack component="form" onSubmit={(event) => void submit(event)} spacing={2}>
      <TextField
        label={getLabel("common.mfaCurrentPassword")}
        type="password"
        autoComplete="current-password"
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        required
        disabled={busy}
        data-testid="mfa-current-password"
      />
      {action !== "start" && <VerificationCode value={code} onChange={setCode} busy={busy} />}
      <Button type="submit" variant="contained" disabled={busy} data-testid="mfa-settings-submit">
        {getLabel(buttonLabel[action])}
      </Button>
    </Stack>
  );
};

/** Collects a six-digit verification code while preserving leading zeros. */
const VerificationCode = ({
  value,
  onChange,
  busy,
}: {
  value: string;
  onChange: (value: string) => void;
  busy: boolean;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <TextField
      label={getLabel("common.mfaCode")}
      autoComplete="one-time-code"
      slotProps={{ htmlInput: { inputMode: "numeric", pattern: "[0-9]{6}" } }}
      value={value}
      onChange={(event) => onChange(event.target.value)}
      required
      disabled={busy}
      data-testid="mfa-settings-code"
    />
  );
};
