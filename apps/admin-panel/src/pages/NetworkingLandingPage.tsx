import { CategoryLandingPage } from "@components/navigation/CategoryLandingPage";
import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import AltRouteIcon from "@mui/icons-material/AltRoute";
import SecurityIcon from "@mui/icons-material/Security";
import { Alert } from "@mui/material";
import { canManageNetworking } from "@routes/networking/access";
import type { ReactElement } from "react";

/** Provides entry points to host route and firewall settings. */
export const NetworkingLandingPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  const { roles } = useRbac();
  if (!canManageNetworking(roles)) {
    return <Alert severity="error">{getLabel("networkManagement.forbidden")}</Alert>;
  }
  return (
    <CategoryLandingPage
      title={getLabel("networkManagement.title")}
      summary={getLabel("networkManagement.summary")}
      cards={[
        {
          title: getLabel("networkManagement.routes"),
          description: getLabel("networkManagement.routeHelp"),
          path: "/networking/routes",
          icon: <AltRouteIcon />,
        },
        {
          title: getLabel("networkManagement.firewall"),
          description: getLabel("networkManagement.firewallHelp"),
          path: "/networking/firewall",
          icon: <SecurityIcon />,
        },
      ]}
    />
  );
};
