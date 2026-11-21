import { useLanguage } from "@lite-nas/language";
import { Button } from "@mui/material";
import type { ReactElement } from "react";
import type { AccountAction } from "./AccountsActionDialog";
import { AccountsGroupsTable } from "./AccountsGroupsTable";
import { AccountsOverview } from "./AccountsOverview";
import { AccountsUsersTable } from "./AccountsUsersTable";
import { useAccounts } from "./accounts-context";

/** Chooses the account inventory for the current Accounts route. */
export const AccountsInventory = ({
  view,
  title,
  onAction,
  onError,
}: {
  view: "overview" | "users" | "system-users" | "groups";
  title: string;
  onAction: (action: AccountAction) => void;
  onError: () => void;
}): ReactElement | null => {
  const { getLabel } = useLanguage();
  const { users, groups, loading } = useAccounts();
  if (loading) return null;
  if (view === "overview") return <AccountsOverview />;
  if (view === "groups") return <AccountsGroupsTable groups={groups} title={title} />;
  return (
    <>
      {view === "users" && (
        <Button
          variant="contained"
          onClick={() => onAction({ kind: "create" })}
          data-testid="accounts-create-button"
        >
          {getLabel("accounts.create")}
        </Button>
      )}
      <AccountsUsersTable
        users={users.filter((user) => user.system === (view === "system-users"))}
        title={title}
        onAction={onAction}
        onError={onError}
      />
    </>
  );
};
