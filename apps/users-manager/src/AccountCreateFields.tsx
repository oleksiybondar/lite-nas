import { useLanguage } from "@lite-nas/language";
import { MenuItem, TextField } from "@mui/material";
import type { ReactElement } from "react";

/** Collects the account name, display name, and group preset. */
export const AccountCreateFields = ({
  name,
  fullName,
  preset,
  setName,
  setFullName,
  setPreset,
}: {
  name: string;
  fullName: string;
  preset: "user" | "admin" | "security";
  setName: (value: string) => void;
  setFullName: (value: string) => void;
  setPreset: (value: "user" | "admin" | "security") => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <>
      <TextField
        label={getLabel("accounts.name")}
        value={name}
        onChange={(event) => setName(event.target.value)}
        required
        inputProps={{ "data-testid": "accounts-name-input" }}
      />
      <TextField
        label={getLabel("accounts.fullName")}
        value={fullName}
        onChange={(event) => setFullName(event.target.value)}
        inputProps={{ "data-testid": "accounts-full-name-input" }}
      />
      <TextField
        select
        label={getLabel("accounts.preset")}
        value={preset}
        onChange={(event) => setPreset(event.target.value as typeof preset)}
        data-testid="accounts-preset-select"
      >
        {(["user", "admin", "security"] as const).map((value) => (
          <MenuItem
            key={value}
            value={value}
            data-test-class="accounts-preset-option"
            data-test-name={value}
          >
            {getLabel(`accounts.preset${value.charAt(0).toUpperCase()}${value.slice(1)}`)}
          </MenuItem>
        ))}
      </TextField>
    </>
  );
};
