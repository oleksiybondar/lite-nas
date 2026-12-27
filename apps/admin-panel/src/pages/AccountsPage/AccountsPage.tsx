import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Stack } from "@mui/material";
import type { ReactElement } from "react";

/** Embeds one Users Manager inventory for authorized host roles. */
export const AccountsPage = ({
  view,
}: {
  view: "overview" | "users" | "system-users" | "groups";
}): ReactElement => {
  const { requireSecurity } = useRbac();
  const { getLabel } = useLanguage();
  if (!requireSecurity()) return <Alert severity="error">{getLabel("accounts.forbidden")}</Alert>;
  return (
    <Stack data-testid="accounts-page">
      <iframe
        title={getLabel(`accounts.${view === "system-users" ? "systemUsers" : view}`)}
        src={`/apps/users-manager/${view}/`}
        data-testid="users-manager-frame"
        style={{ width: "100%", minHeight: "70vh", border: 0 }}
      />
    </Stack>
  );
};
