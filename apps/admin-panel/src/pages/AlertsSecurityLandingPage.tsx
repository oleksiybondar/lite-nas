import { CategoryLandingPage } from "@components/navigation/CategoryLandingPage";
import { buildAlertsPageTitle, buildAlertsRoutePath } from "@helpers/alerts";
import { useLanguage } from "@lite-nas/language";
import NotificationImportantIcon from "@mui/icons-material/NotificationImportant";
import PrivacyTipIcon from "@mui/icons-material/PrivacyTip";
import TableRowsIcon from "@mui/icons-material/TableRows";
import type { ReactElement } from "react";

/**
 * Landing page for security alert dashboards.
 */
export const AlertsSecurityLandingPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <CategoryLandingPage
      cards={[
        {
          description: getLabel("admin.landing.securityAlertsActiveUnacknowledged"),
          icon: <NotificationImportantIcon />,
          path: buildAlertsRoutePath("security", "active-unacknowledged"),
          title: buildAlertsPageTitle("active-unacknowledged", getLabel),
        },
        {
          description: getLabel("admin.landing.securityAlertsActive"),
          icon: <PrivacyTipIcon />,
          path: buildAlertsRoutePath("security", "active"),
          title: buildAlertsPageTitle("active", getLabel),
        },
        {
          description: getLabel("admin.landing.securityAlertsUnacknowledged"),
          icon: <NotificationImportantIcon />,
          path: buildAlertsRoutePath("security", "unacknowledged"),
          title: buildAlertsPageTitle("unacknowledged", getLabel),
        },
        {
          description: getLabel("admin.landing.securityAlertsHistory"),
          icon: <TableRowsIcon />,
          path: buildAlertsRoutePath("security", "all"),
          title: buildAlertsPageTitle("all", getLabel),
        },
      ]}
      overline={getLabel("navigation.Alerts")}
      summary={getLabel("admin.landing.securityAlertsSummary")}
      title={getLabel("navigation.Security")}
    />
  );
};
