import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Stack, Typography } from "@mui/material";
import {
  OperationalSafetyGuidance,
  OperationalSafetyLists,
  OperationalSafetyStatus,
  OperationalSafetyToolbar,
} from "@pages/OperationalSafetyAutomationPage/index";
import { useOperationalSafetyAutomationContext } from "@providers/OperationalSafetyAutomationProvider";
import { type ComponentProps, type ReactElement, useState } from "react";

/** Reports a failed operator request without letting it escape a click handler. */
const runOperatorAction = async (
  action: () => Promise<void>,
  setActionError: (message: string) => void,
): Promise<void> => {
  setActionError("");
  try {
    await action();
  } catch (error) {
    setActionError(error instanceof Error ? error.message : "");
  }
};

/** Confirms cap changes before dispatching the existing operator actions. */
const createListActions = ({
  getLabel,
  runAction,
  setEnabled,
  forceCap,
  forceSet,
  forceStop,
}: {
  getLabel: (key: string) => string;
  runAction: (action: () => Promise<void>) => void;
  setEnabled: (id: string, enabled: boolean) => Promise<void>;
  forceCap: (id: string, enabled: boolean) => Promise<void>;
  forceSet: (id: string, level: "normal" | "warning" | "error" | "critical") => Promise<void>;
  forceStop: (id: string) => Promise<void>;
}): Pick<
  ComponentProps<typeof OperationalSafetyLists>,
  "onSetEnabled" | "onForceCap" | "onForceSet" | "onForceStop"
> => ({
  onSetEnabled: (id, enabled) => {
    if (!enabled || window.confirm(getLabel("admin.operationalSafety.confirmEnable"))) {
      runAction(() => setEnabled(id, enabled));
    }
  },
  onForceCap: (id, enabled) => {
    if (window.confirm(getLabel("admin.operationalSafety.confirmForceCap"))) {
      runAction(() => forceCap(id, enabled));
    }
  },
  onForceSet: (id, level) => {
    if (window.confirm(getLabel("admin.operationalSafety.confirmLevel"))) {
      runAction(() => forceSet(id, level));
    }
  },
  onForceStop: (id) => runAction(() => forceStop(id)),
});

/** Gives administrators visibility and control over operational safety rules and active tasks. */
export const OperationalSafetyAutomationPage = (): ReactElement | null => {
  const { getLabel } = useLanguage();
  const { requireAdmin } = useRbac();
  const {
    rules,
    tasks,
    loading,
    error,
    outcome,
    overrideCapKHz,
    refresh,
    setEnabled,
    forceSet,
    forceStop,
    forceCap,
    search,
    setSearch,
  } = useOperationalSafetyAutomationContext();
  const [actionError, setActionError] = useState("");
  const allowed = requireAdmin();
  if (!allowed) return null;

  const runAction = (action: () => Promise<void>): void => {
    void runOperatorAction(action, setActionError);
  };

  return (
    <Stack data-testid="operational-safety-automation-page" spacing={3}>
      <Typography variant="h1" data-testid="operational-safety-automation-title">
        {getLabel("admin.operationalSafety.title")}
      </Typography>
      <Typography>{getLabel("admin.operationalSafety.summary")}</Typography>
      <OperationalSafetyGuidance overrideCapKHz={overrideCapKHz} />
      <OperationalSafetyToolbar
        search={search}
        onSearch={setSearch}
        onRefresh={() => void refresh()}
      />
      <OperationalSafetyStatus
        loading={loading}
        error={error}
        actionError={actionError}
        outcome={outcome}
      />
      <OperationalSafetyLists
        rules={rules}
        tasks={tasks}
        loading={loading}
        error={error}
        {...createListActions({ getLabel, runAction, setEnabled, forceCap, forceSet, forceStop })}
      />
    </Stack>
  );
};
