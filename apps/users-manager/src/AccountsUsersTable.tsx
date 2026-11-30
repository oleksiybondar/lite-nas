import { useLanguage } from "@lite-nas/language";
import DeleteOutlineIcon from "@mui/icons-material/DeleteOutline";
import GroupIcon from "@mui/icons-material/Group";
import KeyIcon from "@mui/icons-material/Key";
import {
  Box,
  IconButton,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  Tooltip,
} from "@mui/material";
import { Fragment, type ReactElement, useState } from "react";
import type { AccountAction } from "./AccountsActionDialog";
import { useAccounts } from "./accounts-context";
import type { AccountUser } from "./schemas";

/** Uses role names and the account inventory to highlight recognized groups. */
const groupColor = (name: string, privateGroups: ReadonlySet<string>): string => {
  if (["root", "admin", "sudo", "docker"].includes(name)) return "warning.main";
  if (name === "lite-nas" || name.startsWith("lite-nas-")) return "info.main";
  if (privateGroups.has(name)) return "success.main";
  return "text.primary";
};

/** Shows a user's group memberships in their original order with role colors. */
const UserGroupMemberships = ({
  groups,
  privateGroups,
}: {
  groups: string[];
  privateGroups: ReadonlySet<string>;
}): ReactElement => (
  <>
    {groups.map((group, index) => (
      <Fragment key={group}>
        {index > 0 && ", "}
        <Box component="span" sx={{ color: groupColor(group, privateGroups) }}>
          {group}
        </Box>
      </Fragment>
    ))}
  </>
);

/** Shows the mutation actions available for a regular user. */
const UserRowActions = ({
  user,
  busy,
  onAction,
  onRemove,
}: {
  user: AccountUser;
  busy: boolean;
  onAction: (action: AccountAction) => void;
  onRemove: (user: AccountUser) => Promise<void>;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const actions = [
    {
      name: "groups",
      label: getLabel("accounts.editGroups"),
      icon: <GroupIcon />,
      color: "primary",
      onClick: () => onAction({ kind: "groups", user }),
    },
    {
      name: "password",
      label: getLabel("accounts.setPassword"),
      icon: <KeyIcon />,
      color: "primary",
      onClick: () => onAction({ kind: "password", user }),
    },
    {
      name: "remove",
      label: getLabel("accounts.remove"),
      icon: <DeleteOutlineIcon />,
      color: "error",
      onClick: () => void onRemove(user),
    },
  ] as const;
  return (
    <Stack direction="row" spacing={0.5}>
      {actions.map(({ name, label, icon, color, onClick }) => (
        <Tooltip key={name} title={label}>
          <span>
            <IconButton
              aria-label={label}
              color={color}
              disabled={name === "remove" && busy}
              onClick={onClick}
              data-test-class={`accounts-${name}-button`}
              data-test-name={user.name}
            >
              {icon}
            </IconButton>
          </span>
        </Tooltip>
      ))}
    </Stack>
  );
};

/** Lists host users and offers mutation controls only for regular users. */
export const AccountsUsersTable = ({
  users,
  title,
  onAction,
  onError,
}: {
  users: AccountUser[];
  title: string;
  onAction: (action: AccountAction) => void;
  onError: () => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const { users: allUsers, remove } = useAccounts();
  const [busy, setBusy] = useState(false);
  const privateGroups = new Set(
    allUsers
      .filter((user) => !user.system && user.primary_group === user.name)
      .map((user) => user.primary_group),
  );
  /** Confirms removal and holds the row delete buttons busy until it completes. */
  const removeUser = async (user: AccountUser) => {
    if (!window.confirm(`${getLabel("accounts.confirmRemove")} ${user.name}?`)) return;
    setBusy(true);
    try {
      await remove(user.name);
    } catch {
      onError();
    } finally {
      setBusy(false);
    }
  };
  return (
    <Box sx={{ overflowX: "auto" }}>
      <Table size="small" aria-label={title} data-testid="accounts-users-table">
        <TableHead>
          <TableRow>
            <TableCell>{getLabel("accounts.name")}</TableCell>
            <TableCell sx={{ color: "warning.main" }}>UID</TableCell>
            <TableCell>{getLabel("accounts.fullName")}</TableCell>
            <TableCell>{getLabel("accounts.groups")}</TableCell>
            <TableCell>{getLabel("accounts.actions")}</TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {users.map((user) => (
            <TableRow
              key={user.name}
              data-test-class="accounts-user-row"
              data-test-name={user.name}
            >
              <TableCell sx={{ color: "primary.main" }}>{user.name}</TableCell>
              <TableCell sx={{ color: "warning.main" }}>{user.uid}</TableCell>
              <TableCell>{user.full_name}</TableCell>
              <TableCell>
                <UserGroupMemberships groups={user.groups} privateGroups={privateGroups} />
              </TableCell>
              <TableCell>
                {!user.system && (
                  <UserRowActions
                    user={user}
                    busy={busy}
                    onAction={onAction}
                    onRemove={removeUser}
                  />
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </Box>
  );
};
