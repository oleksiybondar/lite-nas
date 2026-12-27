import { useLanguage } from "@lite-nas/language";
import {
  Button,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from "@mui/material";
import type { smbShareSchema } from "@schemas/sharing";
import type { ReactElement } from "react";
import type { z } from "zod";

type Props = {
  users: string[];
  shares: z.infer<typeof smbShareSchema>[];
  onChangePassword: (user: string) => void;
};

/** Lists enrolled Samba accounts and the managed shares that explicitly allow each account. */
export const SharingUsers = ({ users, shares, onChangePassword }: Props): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack spacing={1.5} data-testid="sharing-users">
      {users.length === 0 ? (
        <Paper variant="outlined" sx={{ p: 2 }}>
          <Typography>{getLabel("sharing.noEnrolledUsers")}</Typography>
        </Paper>
      ) : (
        <TableContainer component={Paper} variant="outlined">
          <Table size="small" aria-label={getLabel("sharing.enrolled")}>
            <TableHead>
              <TableRow>
                <TableCell scope="col">{getLabel("sharing.smbUser")}</TableCell>
                <TableCell scope="col">{getLabel("sharing.assignedShares")}</TableCell>
                <TableCell scope="col" align="right">
                  {getLabel("sharing.actions")}
                </TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {users.map((user) => {
                const allowedShares = shares.filter((share) => share.users.includes(user));
                return (
                  <TableRow
                    key={user}
                    hover
                    data-test-class="sharing-user-row"
                    data-test-name={user}
                  >
                    <TableCell component="th" scope="row">
                      {user}
                    </TableCell>
                    <TableCell>
                      {allowedShares.length
                        ? allowedShares.map((share) => share.name).join(", ")
                        : getLabel("sharing.noAssignedShares")}
                    </TableCell>
                    <TableCell align="right">
                      <Button
                        size="small"
                        onClick={() => onChangePassword(user)}
                        data-test-class="sharing-change-password"
                        data-test-name={user}
                      >
                        {getLabel("common.passwordChange")}
                      </Button>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </TableContainer>
      )}
    </Stack>
  );
};
