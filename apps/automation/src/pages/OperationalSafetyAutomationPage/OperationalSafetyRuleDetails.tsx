import { useLanguage } from "@lite-nas/language";
import {
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Stack,
  Typography,
} from "@mui/material";
import type { OperationalSafetyRule } from "@schemas/operational-safety-automation";
import { type ReactElement, useState } from "react";

/** Displays the configured explanation and operator guidance for one rule. */
export const OperationalSafetyRuleDetails = ({
  rule,
}: {
  rule: OperationalSafetyRule;
}): ReactElement | null => {
  const { getLabel } = useLanguage();
  const [open, setOpen] = useState(false);
  if (!rule.explanation && !rule.mitigation) return null;
  return (
    <>
      <Button data-testid={`operational-safety-details-${rule.id}`} onClick={() => setOpen(true)}>
        {getLabel("admin.operationalSafety.details")}
      </Button>
      <Dialog
        open={open}
        onClose={() => setOpen(false)}
        data-testid="operational-safety-rule-details"
        fullWidth
      >
        <DialogTitle>{rule.name}</DialogTitle>
        <DialogContent>
          <Stack spacing={1.5} sx={{ pt: 1 }}>
            {rule.description && <Typography>{rule.description}</Typography>}
            {rule.explanation && (
              <>
                <Typography variant="subtitle2">
                  {getLabel("admin.operationalSafety.explanation")}
                </Typography>
                <Typography sx={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>
                  {rule.explanation}
                </Typography>
              </>
            )}
            {rule.mitigation && (
              <>
                <Typography variant="subtitle2">
                  {getLabel("admin.operationalSafety.mitigation")}
                </Typography>
                <Typography sx={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>
                  {rule.mitigation}
                </Typography>
              </>
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setOpen(false)}>
            {getLabel("admin.operationalSafety.close")}
          </Button>
        </DialogActions>
      </Dialog>
    </>
  );
};
