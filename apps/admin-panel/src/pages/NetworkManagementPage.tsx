import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Stack } from "@mui/material";
import { canManageNetworking } from "@routes/networking/access";
import type { ReactElement } from "react";

/** Embeds the standalone route or firewall settings view for sudo operators. */
export const NetworkManagementPage = ({ view }: { view: "routes" | "firewall" }): ReactElement => {
  const { roles } = useRbac();
  const { getLabel } = useLanguage();
  if (!canManageNetworking(roles)) {
    return <Alert severity="error">{getLabel("networkManagement.forbidden")}</Alert>;
  }
  return (
    <Stack data-testid={`networking-${view}-page`}>
      <iframe
        title={getLabel(`networkManagement.${view}`)}
        src={`/apps/network-management/${view}/`}
        data-testid={`networking-${view}-frame`}
        style={{ width: "100%", minHeight: "70vh", border: 0 }}
      />
    </Stack>
  );
};
