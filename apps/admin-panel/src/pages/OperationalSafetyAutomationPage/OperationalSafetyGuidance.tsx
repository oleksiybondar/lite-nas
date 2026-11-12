import { useLanguage } from "@lite-nas/language";
import { Alert, Box, Typography } from "@mui/material";
import type { ReactElement } from "react";

/** Explains the host CPU command and the effect of an active operator override. */
export const OperationalSafetyGuidance = ({
  overrideCapKHz,
}: {
  overrideCapKHz: number;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <>
      <Alert severity="warning">{getLabel("admin.operationalSafety.frequencyRisk")}</Alert>
      {overrideCapKHz > 0 && (
        <Alert severity="warning" data-testid="operational-safety-override-active">
          {getLabel("admin.operationalSafety.overrideActive").replace(
            "{cap}",
            String(overrideCapKHz),
          )}
        </Alert>
      )}
      <Typography variant="h2">{getLabel("admin.operationalSafety.manualCliTitle")}</Typography>
      <Typography>{getLabel("admin.operationalSafety.manualCliIntro")}</Typography>
      <Box
        component="pre"
        sx={{ overflowX: "auto", p: 2, bgcolor: "action.hover" }}
        data-testid="operational-safety-cli-commands"
      >
        {`for policy in /sys/devices/system/cpu/cpufreq/policy*; do
  printf '%s: ' "$policy"
  cat "$policy/scaling_min_freq" "$policy/scaling_max_freq" "$policy/cpuinfo_max_freq"
done
sudo cpupower frequency-set --max 1500MHz
cpupower frequency-info`}
      </Box>
      <Typography>{getLabel("admin.operationalSafety.manualCliAfter")}</Typography>
    </>
  );
};
