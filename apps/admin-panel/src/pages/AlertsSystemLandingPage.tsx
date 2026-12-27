import { CategoryLandingPage } from "@components/navigation/CategoryLandingPage";
import { buildAlertsPageTitle, buildAlertsRoutePath } from "@helpers/alerts";
import { useLanguage } from "@lite-nas/language";
import NotificationImportantIcon from "@mui/icons-material/NotificationImportant";
import PrivacyTipIcon from "@mui/icons-material/PrivacyTip";
import TableRowsIcon from "@mui/icons-material/TableRows";
import type { ReactElement } from "react";

/**
 * Landing page for system alert dashboards.
 */
export const AlertsSystemLandingPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <CategoryLandingPage
      cards={[
        {
          description: getLabel("admin.landing.systemAlertsActiveUnacknowledged"),
          icon: <NotificationImportantIcon />,
          path: buildAlertsRoutePath("system", "active-unacknowledged"),
          title: buildAlertsPageTitle("active-unacknowledged", getLabel),
        },
        {
          description: getLabel("admin.landing.systemAlertsActive"),
          icon: <PrivacyTipIcon />,
          path: buildAlertsRoutePath("system", "active"),
          title: buildAlertsPageTitle("active", getLabel),
        },
        {
          description: getLabel("admin.landing.systemAlertsUnacknowledged"),
          icon: <NotificationImportantIcon />,
          path: buildAlertsRoutePath("system", "unacknowledged"),
          title: buildAlertsPageTitle("unacknowledged", getLabel),
        },
        {
          description: getLabel("admin.landing.systemAlertsHistory"),
          icon: <TableRowsIcon />,
          path: buildAlertsRoutePath("system", "all"),
          title: buildAlertsPageTitle("all", getLabel),
        },
      ]}
      overline={getLabel("navigation.Alerts")}
      summary={getLabel("admin.landing.systemAlertsSummary")}
      title={getLabel("navigation.System")}
    />
  );
};
