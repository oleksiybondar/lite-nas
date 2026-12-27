import { CategoryLandingPage } from "@components/navigation/CategoryLandingPage";
import { useLanguage } from "@lite-nas/language";
import AppsRoundedIcon from "@mui/icons-material/AppsRounded";
import MonitorHeartRoundedIcon from "@mui/icons-material/MonitorHeartRounded";
import PaletteRoundedIcon from "@mui/icons-material/PaletteRounded";
import StorageRoundedIcon from "@mui/icons-material/StorageRounded";
import TableRowsIcon from "@mui/icons-material/TableRows";
import type { ReactElement } from "react";

/**
 * Landing page for admin-panel application settings categories.
 */
export const PreferencesApplicationSettingsPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <CategoryLandingPage
      cards={[
        {
          description: getLabel("admin.logFiles.settingsSummary"),
          icon: <TableRowsIcon />,
          path: "/preferences/application/logging",
          title: getLabel("navigation.Logging"),
        },
        {
          description: getLabel("admin.landing.themeSettingsOverview"),
          icon: <PaletteRoundedIcon />,
          path: "/preferences/application/theme",
          title: getLabel("navigation.Theme"),
        },
        {
          description: getLabel("admin.landing.monitoringSettingsOverview"),
          icon: <MonitorHeartRoundedIcon />,
          path: "/preferences/application/monitoring",
          title: getLabel("navigation.Monitoring"),
        },
        {
          description: getLabel("zfs.settingsSummary"),
          icon: <StorageRoundedIcon />,
          path: "/preferences/application/zfs",
          title: getLabel("navigation.ZFS"),
        },
        {
          description: getLabel("docker.settingsSummary"),
          icon: <AppsRoundedIcon />,
          path: "/preferences/application/containers",
          title: getLabel("docker.containers"),
        },
      ]}
      overline={getLabel("navigation.Preferences")}
      summary={getLabel("admin.landing.applicationSettingsSummary")}
      title={getLabel("navigation.Application settings")}
    />
  );
};
