import { useLanguage } from "@lite-nas/language";
import { Typography } from "@mui/material";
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
  search,
  onAction,
  onError,
}: {
  view: "overview" | "users" | "system-users" | "groups";
  title: string;
  search: string;
  onAction: (action: AccountAction) => void;
  onError: () => void;
}): ReactElement | null => {
  const { getLabel } = useLanguage();
  const { users, groups, loading } = useAccounts();
  if (loading) return null;
  switch (view) {
    case "overview":
      return <AccountsOverview />;
    case "groups":
      return <AccountsGroupsTable groups={groups} title={title} />;
  }
  const query = view === "users" ? search.trim().toLocaleLowerCase() : "";
  const visibleUsers = users.filter(
    (user) =>
      user.system === (view === "system-users") &&
      (!query ||
        [user.name, user.full_name, String(user.uid), ...user.groups].some((value) =>
          value.toLocaleLowerCase().includes(query),
        )),
  );
  if (query && visibleUsers.length === 0) {
    return <Typography role="status">{getLabel("accounts.noMatches")}</Typography>;
  }
  return (
    <AccountsUsersTable users={visibleUsers} title={title} onAction={onAction} onError={onError} />
  );
};
