import { useLanguage } from "@lite-nas/language";
import { Alert } from "@mui/material";
import type { ReactElement } from "react";

/** Warns about operator cap changes and reports an active override. */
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
    </>
  );
};
