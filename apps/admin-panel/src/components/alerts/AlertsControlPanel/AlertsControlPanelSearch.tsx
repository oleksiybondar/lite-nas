import { useAlertsControlPanel } from "@hooks/useAlertsControlPanel";
import { useLanguage } from "@lite-nas/language";
import SearchIcon from "@mui/icons-material/Search";
import InputAdornment from "@mui/material/InputAdornment";
import TextField from "@mui/material/TextField";
import type { ReactElement } from "react";

/**
 * Renders the local search-highlight input for alerts page content.
 */
export const AlertsControlPanelSearch = (): ReactElement => {
  const { search, setSearch } = useAlertsControlPanel();
  const { getLabel } = useLanguage();

  return (
    <TextField
      data-testid="alerts-search-control"
      label={getLabel("admin.alerts.searchCurrentPage")}
      name="alertsSearch"
      onChange={(event) => {
        setSearch(event.target.value);
      }}
      size="small"
      slotProps={{
        input: {
          startAdornment: (
            <InputAdornment position="start">
              <SearchIcon />
            </InputAdornment>
          ),
        },
      }}
      sx={{ flex: { xs: "1 1 100%", sm: "1 1 220px" }, maxWidth: 480, minWidth: 0 }}
      value={search}
    />
  );
};
