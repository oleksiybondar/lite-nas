import { useLanguage } from "@lite-nas/language";
import { TextField } from "@mui/material";
import type { ReactElement } from "react";
import { accountPasswordSchema } from "./schemas";

/** Collects a PAM password twice for confirmation before submission. */
export const AccountPasswordFields = ({
  password,
  confirmation,
  setPassword,
  setConfirmation,
}: {
  password: string;
  confirmation: string;
  setPassword: (value: string) => void;
  setConfirmation: (value: string) => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const passwordValid = accountPasswordSchema.safeParse({ password }).success;
  const confirmationMismatch = confirmation.length > 0 && password !== confirmation;
  return (
    <>
      <TextField
        type="password"
        label={getLabel("accounts.password")}
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        error={password.length > 0 && !passwordValid}
        helperText={getLabel(
          password.length > 0 && !passwordValid
            ? "accounts.passwordWeak"
            : "accounts.passwordPolicy",
        )}
        required
        inputProps={{ "data-testid": "accounts-password-input" }}
      />
      <TextField
        type="password"
        label={getLabel("accounts.confirmPassword")}
        value={confirmation}
        onChange={(event) => setConfirmation(event.target.value)}
        error={confirmationMismatch}
        helperText={confirmationMismatch ? getLabel("accounts.passwordMismatch") : undefined}
        required
        inputProps={{ "data-testid": "accounts-confirm-password-input" }}
      />
    </>
  );
};
