import { AlertsControlPanelFilters } from "@components/alerts/AlertsControlPanel/AlertsControlPanelFilters";
import { AlertsControlPanelSearch } from "@components/alerts/AlertsControlPanel/AlertsControlPanelSearch";
import { useAlertsControlPanel } from "@hooks/useAlertsControlPanel";
import { useLanguage } from "@lite-nas/language";
import FilterAltOffOutlinedIcon from "@mui/icons-material/FilterAltOffOutlined";
import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import type { ReactElement, ReactNode } from "react";

/**
 * Groups search and list actions above the alert filters.
 */
export const AlertsControlPanel = ({
  actions,
}: {
  /** List actions supplied by the page. */
  actions?: ReactNode;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const { clearFilters } = useAlertsControlPanel();
  return (
    <Paper data-testid="alerts-control-panel" variant="outlined" sx={{ p: 2 }}>
      <Stack spacing={1.5}>
        <Stack
          alignItems="center"
          data-testid="alerts-search-panel"
          direction="row"
          flexWrap="wrap"
          spacing={1}
          useFlexGap
        >
          <AlertsControlPanelSearch />
          <Button
            data-testid="alerts-clear-filters-button"
            onClick={clearFilters}
            startIcon={<FilterAltOffOutlinedIcon />}
          >
            {getLabel("admin.alerts.clearFilters")}
          </Button>
          {actions}
        </Stack>
        <Stack data-testid="alerts-filters-panel">
          <AlertsControlPanelFilters />
        </Stack>
      </Stack>
    </Paper>
  );
};
