import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Box, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";
import { AddTargetForm, MonitoringContent } from "./ServiceMonitoringWidgets";
import { useServiceMonitoring } from "./useServiceMonitoring";

/**
 * Admin page for selecting the systemd units Watchdog monitors and the state
 * and recovery policy it applies to each unit.
 */
export const ServiceMonitoringPage = (): ReactElement => {
  const { requireAdmin } = useRbac();
  const { getLabel } = useLanguage();
  const isAdmin = requireAdmin();
  const monitoring = useServiceMonitoring(isAdmin);
  if (!isAdmin) return <Alert severity="error">{getLabel("admin.watchdog.adminRequired")}</Alert>;
  const { form, setForm } = monitoring;
  const addForm = (
    <AddTargetForm
      availableServices={monitoring.availableServices}
      selectedService={form.selectedService}
      selectedState={form.selectedState}
      selectedRecovery={form.selectedRecovery}
      onServiceChange={(selectedService) => setForm((current) => ({ ...current, selectedService }))}
      onStateChange={(selectedState) => setForm((current) => ({ ...current, selectedState }))}
      onRecoveryChange={(selectedRecovery) =>
        setForm((current) => ({ ...current, selectedRecovery }))
      }
      onAdd={monitoring.addTarget}
    />
  );
  return (
    <Stack spacing={2} data-testid="service-monitoring-page">
      <Box>
        <Typography variant="h4" component="h1" data-testid="service-monitoring-title">
          {getLabel("admin.watchdog.title")}
        </Typography>
        <Typography color="text.secondary">{getLabel("admin.watchdog.summary")}</Typography>
      </Box>
      <MonitoringContent
        error={monitoring.error}
        saved={monitoring.saved}
        loading={monitoring.loading}
        saving={monitoring.saving}
        hasChanges={monitoring.hasChanges}
        onApply={() => void monitoring.apply()}
        addForm={addForm}
        targets={monitoring.targets}
        inventory={monitoring.inventory}
        onUpdate={monitoring.updateTarget}
        onRemove={monitoring.removeTarget}
      />
    </Stack>
  );
};
