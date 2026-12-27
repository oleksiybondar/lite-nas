import { Checkbox, FormControlLabel, Typography } from "@mui/material";
import type { ReactElement } from "react";
import type { AccountGroup, AccountUser } from "./schemas";

/** Selects supplementary groups while keeping the user's primary group fixed. */
export const AccountGroupsFields = ({
  user,
  groups,
  selected,
  onChange,
}: {
  user: AccountUser;
  groups: AccountGroup[];
  selected: string[];
  onChange: (groups: string[]) => void;
}): ReactElement => (
  <>
    <Typography>{user.name}</Typography>
    {groups.map((group) => (
      <FormControlLabel
        key={group.name}
        data-test-class="accounts-group-option"
        data-test-name={group.name}
        label={group.name}
        control={
          <Checkbox
            checked={group.name === user.primary_group || selected.includes(group.name)}
            disabled={group.name === user.primary_group}
            onChange={(event) =>
              onChange(
                event.target.checked
                  ? [...selected, group.name]
                  : selected.filter((name) => name !== group.name),
              )
            }
          />
        }
      />
    ))}
  </>
);
