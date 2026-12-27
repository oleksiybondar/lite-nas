import SearchIcon from "@mui/icons-material/Search";
import { InputAdornment, TextField } from "@mui/material";
import type { ReactElement } from "react";

/** Provides the compact inventory search field for log sources and loaded entries. */
export const LogSearchField = ({
  label,
  testId,
  value,
  onChange,
}: {
  label: string;
  testId: string;
  value: string;
  onChange: (value: string) => void;
}): ReactElement => (
  <TextField
    label={label}
    name={testId}
    size="small"
    value={value}
    onChange={(event) => onChange(event.target.value)}
    data-testid={testId}
    sx={{ flex: "1 1 16rem", maxWidth: 480 }}
    slotProps={{
      input: {
        startAdornment: (
          <InputAdornment position="start">
            <SearchIcon />
          </InputAdornment>
        ),
      },
    }}
  />
);
