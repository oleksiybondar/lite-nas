import { Alert, Stack } from "@mui/material";
import type { ReactElement } from "react";
import { AccountCreateFields } from "./AccountCreateFields";
import { AccountGroupsFields } from "./AccountGroupsFields";
import { AccountPasswordFields } from "./AccountPasswordFields";
import type { AccountAction } from "./AccountsActionDialog";
import type { AccountGroup } from "./schemas";
import type { AccountForm } from "./useAccountAction";

/** Identifies account actions that require a PAM password. */
const needsPassword = (action: AccountAction | null): boolean =>
  action?.kind === "create" || action?.kind === "password";

/** Shows the fields required for the selected account mutation. */
export const AccountActionFields = ({
  action,
  groups,
  form,
}: {
  action: AccountAction | null;
  groups: AccountGroup[];
  form: AccountForm;
}): ReactElement => (
  <Stack spacing={2} sx={{ mt: 1 }}>
    {action?.kind === "create" && (
      <AccountCreateFields
        name={form.name}
        fullName={form.fullName}
        preset={form.preset}
        setName={form.setName}
        setFullName={form.setFullName}
        setPreset={form.setPreset}
      />
    )}
    {action?.kind === "groups" && (
      <AccountGroupsFields
        user={action.user}
        groups={groups}
        selected={
          form.selectedGroups ??
          action.user.groups.filter((group) => group !== action.user.primary_group)
        }
        onChange={form.setSelectedGroups}
      />
    )}
    {needsPassword(action) && (
      <AccountPasswordFields
        password={form.password}
        confirmation={form.confirmation}
        setPassword={form.setPasswordValue}
        setConfirmation={form.setConfirmation}
      />
    )}
    {form.feedback && <Alert severity="error">{form.feedback}</Alert>}
  </Stack>
);
