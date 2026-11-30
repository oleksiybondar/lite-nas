import { useLanguage } from "@lite-nas/language";
import { Box, Table, TableBody, TableCell, TableHead, TableRow } from "@mui/material";
import type { ReactElement } from "react";
import type { AccountGroup } from "./schemas";

/** Shows local host groups and their explicit members without mutation controls. */
export const AccountsGroupsTable = ({
  groups,
  title,
}: {
  groups: AccountGroup[];
  title: string;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Box sx={{ overflowX: "auto" }}>
      <Table size="small" aria-label={title} data-testid="accounts-groups-table">
        <TableHead>
          <TableRow>
            <TableCell>{getLabel("accounts.name")}</TableCell>
            <TableCell sx={{ color: "warning.main" }}>GID</TableCell>
            <TableCell>{getLabel("accounts.members")}</TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {groups.map((group) => (
            <TableRow
              key={group.name}
              data-test-class="accounts-group-row"
              data-test-name={group.name}
            >
              <TableCell sx={{ color: "primary.main" }}>{group.name}</TableCell>
              <TableCell sx={{ color: "warning.main" }}>{group.gid}</TableCell>
              <TableCell>{group.members.join(", ")}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </Box>
  );
};
