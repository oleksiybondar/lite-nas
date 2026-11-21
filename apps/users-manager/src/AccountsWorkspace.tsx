import { useLanguage } from "@lite-nas/language";
import { Alert, CircularProgress, Stack, Typography } from "@mui/material";
import { type ReactElement, useState } from "react";
import { type AccountAction, AccountsActionDialog } from "./AccountsActionDialog";
import { AccountsInventory } from "./AccountsInventory";
import { useAccounts } from "./accounts-context";

/** Displays the selected account inventory and opens account actions. */
export const AccountsWorkspace = ({
  view,
}: {
  view: "overview" | "users" | "system-users" | "groups";
}): ReactElement => {
  const { getLabel } = useLanguage();
  const { groups, loading, error } = useAccounts();
  const [action, setAction] = useState<AccountAction | null>(null);
  const [feedback, setFeedback] = useState("");
  const title = getLabel(`accounts.${view === "system-users" ? "systemUsers" : view}`);
  const showError = () => setFeedback(getLabel("accounts.actionFailed"));
  return (
    <Stack spacing={2} data-testid={`accounts-${view}-page`}>
      <Typography variant="h4" data-testid="accounts-title">
        {title}
      </Typography>
      {view === "overview" && (
        <Typography color="text.secondary">{getLabel("accounts.overviewSummary")}</Typography>
      )}
      {error && <Alert severity="error">{getLabel("accounts.loadFailed")}</Alert>}
      {feedback && <Alert severity="error">{feedback}</Alert>}
      {loading && <CircularProgress aria-label={getLabel("accounts.loading")} />}
      <AccountsInventory view={view} title={title} onAction={setAction} onError={showError} />
      <AccountsActionDialog
        action={action}
        groups={groups}
        onClose={() => setAction(null)}
        onError={showError}
      />
    </Stack>
  );
};
