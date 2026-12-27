import { MenuItem, TextField } from "@mui/material";
import type { ReactElement } from "react";

/** Renders a labeled log source or severity selector with stable option hooks. */
export const LogFileSelect = ({
  name,
  label,
  value,
  choices,
  onChange,
}: {
  name: "log-file" | "log-file-level";
  label: string;
  value: string;
  choices: ReadonlyArray<readonly [string, string]>;
  onChange: (value: string) => void;
}): ReactElement => (
  <TextField
    select
    name={name}
    label={label}
    value={value}
    data-testid={`${name}-select`}
    sx={{ minWidth: { md: 150 }, maxWidth: "100%" }}
    slotProps={{ select: { displayEmpty: true }, inputLabel: { shrink: true } }}
    onChange={(event) => onChange(event.target.value)}
  >
    {choices.map(([key, text]) => (
      <MenuItem key={key} value={key} data-test-class={`${name}-option`} data-test-name={key}>
        {text}
      </MenuItem>
    ))}
  </TextField>
);
