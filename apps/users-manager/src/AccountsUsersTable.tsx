import { useLanguage } from "@lite-nas/language";
import {
  Box,
  Button,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
} from "@mui/material";
import { type ReactElement, useState } from "react";
import type { AccountAction } from "./AccountsActionDialog";
import { useAccounts } from "./accounts-context";
import type { AccountUser } from "./schemas";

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
  const { remove } = useAccounts();
  const [busy, setBusy] = useState(false);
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
            <TableCell>UID</TableCell>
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
              <TableCell>{user.name}</TableCell>
              <TableCell>{user.uid}</TableCell>
              <TableCell>{user.full_name}</TableCell>
              <TableCell>{user.groups.join(", ")}</TableCell>
              <TableCell>
                {!user.system && (
                  <Stack direction="row" spacing={1}>
                    <Button
                      onClick={() => onAction({ kind: "groups", user })}
                      data-test-class="accounts-groups-button"
                      data-test-name={user.name}
                    >
                      {getLabel("accounts.editGroups")}
                    </Button>
                    <Button
                      onClick={() => onAction({ kind: "password", user })}
                      data-test-class="accounts-password-button"
                      data-test-name={user.name}
                    >
                      {getLabel("accounts.setPassword")}
                    </Button>
                    <Button
                      color="error"
                      disabled={busy}
                      onClick={() => {
                        void removeUser(user);
                      }}
                      data-test-class="accounts-remove-button"
                      data-test-name={user.name}
                    >
                      {getLabel("accounts.remove")}
                    </Button>
                  </Stack>
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </Box>
  );
};
