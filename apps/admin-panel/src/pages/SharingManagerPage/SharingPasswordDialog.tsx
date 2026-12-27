import { useApi } from "@hooks/useApi";
import { useLanguage } from "@lite-nas/language";
import {
  Alert,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Stack,
  TextField,
} from "@mui/material";
import { type FormEvent, type ReactElement, useId, useState } from "react";

/** Checks the SMB password constraints before sending it to the gateway. */
function isValidPassword(password: string): boolean {
  return password.length > 0 && [...password].length <= 256 && !/[\r\n\0]/.test(password);
}

/** Checks the password confirmation and local SMB constraints. */
function passwordError(values: FormData, password: string) {
  if (password !== values.get("confirmation")) return "accounts.passwordMismatch";
  if (!isValidPassword(password)) return "sharing.invalid";
}

/** Owns the password submission and its feedback. */
function usePasswordChange(name: string, onSaved: () => void) {
  const { getLabel } = useLanguage();
  const { put } = useApi();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  /** Validates confirmation and submits a write-only SMB password. */
  const submit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault();
    const values = new FormData(event.currentTarget);
    const password = String(values.get("password") ?? "");
    const invalid = passwordError(values, password);
    if (invalid) {
      setError(getLabel(invalid));
      return;
    }
    setError("");
    setSaving(true);
    await put(`/api/sharing/cifs/users/${encodeURIComponent(name)}/password`, { password })
      .execute()
      .then((response) => {
        if (!response.ok) throw new Error("SMB password change failed");
        onSaved();
      })
      .catch(() => setError(getLabel("common.passwordChangeFailed")))
      .finally(() => setSaving(false));
  };

  return { submit, saving, error };
}

/** Changes the enrolled user's SMB credential through the authenticated gateway. */
export const SharingPasswordDialog = ({
  name,
  onClose,
  onSaved,
}: {
  name: string;
  onClose: () => void;
  onSaved: () => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const titleId = useId();

  const { submit, saving, error } = usePasswordChange(name, onSaved);

  return (
    <Dialog
      open
      onClose={saving ? undefined : onClose}
      aria-labelledby={titleId}
      fullWidth
      maxWidth="xs"
    >
      <form onSubmit={(event) => void submit(event)} data-testid="sharing-password-form">
        <DialogTitle id={titleId}>
          {getLabel("sharing.changePasswordTitle").replace("{user}", name)}
        </DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {error && <Alert severity="error">{error}</Alert>}
            <TextField
              name="password"
              autoFocus
              required
              autoComplete="new-password"
              type="password"
              label={getLabel("sharing.newPassword")}
              disabled={saving}
              data-testid="sharing-new-password"
            />
            <TextField
              name="confirmation"
              required
              autoComplete="new-password"
              type="password"
              label={getLabel("sharing.confirmPassword")}
              disabled={saving}
              data-testid="sharing-confirm-password"
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose} disabled={saving}>
            {getLabel("common.cancel")}
          </Button>
          <Button
            type="submit"
            variant="contained"
            disabled={saving}
            data-testid="sharing-password-submit"
          >
            {getLabel("common.passwordChange")}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};
