import { useLanguage } from "@lite-nas/language";
import { Button, Paper, Stack, Switch, Typography } from "@mui/material";
import type { OperationalSafetyRule } from "@schemas/operational-safety-automation";
import type { ReactElement } from "react";
import { OperationalSafetyRuleDetails } from "./OperationalSafetyRuleDetails";

/** Resolves the configured startup state shown beside a rule. */
const startupStateKey = (rule: OperationalSafetyRule): string =>
  rule.configured_enabled ? "admin.operationalSafety.enabled" : "admin.operationalSafety.disabled";

/** Displays one configured rule and its temporary enablement control. */
export const OperationalSafetyRuleCard = ({
  rule,
  onSetEnabled,
  onForceCap,
}: {
  rule: OperationalSafetyRule;
  onSetEnabled: (id: string, enabled: boolean) => void;
  onForceCap: (id: string, enabled: boolean) => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const stateLabel = getLabel(startupStateKey(rule));
  const toggleLabel = getLabel(
    rule.enabled ? "admin.operationalSafety.disableRule" : "admin.operationalSafety.enableRule",
  );
  return (
    <Paper
      variant="outlined"
      sx={{ p: 2, borderLeft: 4, borderLeftColor: rule.enabled ? "success.main" : "warning.main" }}
      data-test-class="operational-safety-rule"
      data-test-name={rule.id}
    >
      <Stack direction="row" alignItems="center" justifyContent="space-between" spacing={2}>
        <Stack spacing={0.5}>
          <Typography variant="h6">{rule.name}</Typography>
          {rule.description && <Typography>{rule.description}</Typography>}
          <Typography variant="body2">
            {getLabel("admin.operationalSafety.ruleId")}: {rule.id}
          </Typography>
          <Typography variant="body2">
            {getLabel("admin.operationalSafety.startupState")}: {stateLabel} ·{" "}
            {getLabel("admin.operationalSafety.outputPrefix")}: {rule.output_id_prefix} ·{" "}
            {getLabel("admin.operationalSafety.cooldown")}: {rule.cooldown}
          </Typography>
        </Stack>
        <Switch
          checked={rule.enabled}
          inputProps={{ "aria-label": toggleLabel }}
          onChange={(_, checked) => onSetEnabled(rule.id, checked)}
        />
      </Stack>
      <OperationalSafetyRuleDetails rule={rule} />
      {rule.active_khz && rule.normal_khz ? (
        <Stack direction={{ xs: "column", sm: "row" }} spacing={1} sx={{ mt: 2 }}>
          <Button
            data-test-class="operational-safety-force-enable"
            data-test-name={rule.id}
            onClick={() => onForceCap(rule.id, true)}
          >
            {getLabel("admin.operationalSafety.forceEnable")} ({rule.active_khz} kHz)
          </Button>
          <Button
            data-test-class="operational-safety-force-disable"
            data-test-name={rule.id}
            color="warning"
            onClick={() => onForceCap(rule.id, false)}
          >
            {getLabel("admin.operationalSafety.forceDisable")} ({rule.normal_khz} kHz)
          </Button>
        </Stack>
      ) : null}
    </Paper>
  );
};
