import { useLanguage } from "@lite-nas/language";
import { TextField } from "@mui/material";
import type { ReactElement } from "react";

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
  return (
    <>
      <TextField
        type="password"
        label={getLabel("accounts.password")}
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        required
        inputProps={{ "data-testid": "accounts-password-input" }}
      />
      <TextField
        type="password"
        label={getLabel("accounts.confirmPassword")}
        value={confirmation}
        onChange={(event) => setConfirmation(event.target.value)}
        required
        inputProps={{ "data-testid": "accounts-confirm-password-input" }}
      />
    </>
  );
};
