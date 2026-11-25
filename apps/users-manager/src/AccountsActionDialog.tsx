import { useLanguage } from "@lite-nas/language";
import { Button, Dialog, DialogActions, DialogContent, DialogTitle } from "@mui/material";
import type { ReactElement } from "react";
import { AccountActionFields } from "./AccountActionFields";
import type { AccountGroup, AccountUser } from "./schemas";
import { useAccountAction } from "./useAccountAction";

/** One supported account mutation, with its target where needed. */
export type AccountAction = { kind: "create" } | { kind: "groups" | "password"; user: AccountUser };

/** Renders and submits the selected PAM or host account action. */
export const AccountsActionDialog = ({
  action,
  groups,
  onClose,
  onError,
}: {
  action: AccountAction | null;
  groups: AccountGroup[];
  onClose: () => void;
  onError: () => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const form = useAccountAction(action, onClose, onError);
  const titleKey = { create: "create", groups: "editGroups", password: "setPassword" }[
    action?.kind ?? "create"
  ];
  return (
    <Dialog
      open={action !== null}
      onClose={form.close}
      maxWidth="sm"
      fullWidth
      data-testid="accounts-action-dialog"
    >
      <form
        onSubmit={(event) => {
          void form.submit(event);
        }}
        data-testid="accounts-action-form"
      >
        <DialogTitle>{getLabel(`accounts.${titleKey}`)}</DialogTitle>
        <DialogContent>
          <AccountActionFields action={action} groups={groups} form={form} />
        </DialogContent>
        <DialogActions>
          <Button onClick={form.close}>{getLabel("accounts.cancel")}</Button>
          <Button type="submit" disabled={!form.canSubmit} data-testid="accounts-save-button">
            {getLabel("accounts.save")}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};
