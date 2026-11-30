import { CategoryLandingPage } from "@components/navigation/CategoryLandingPage";
import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import FactCheckIcon from "@mui/icons-material/FactCheck";
import FolderOpenIcon from "@mui/icons-material/FolderOpen";
import TableRowsIcon from "@mui/icons-material/TableRows";
import type { ReactElement } from "react";

/** Presents the journal, file viewer, and automated detection catalog to security users. */
export const LogsLandingPage = (): ReactElement | null => {
  const { requireSecurity } = useRbac();
  const { getLabel } = useLanguage();
  if (!requireSecurity()) return null;

  return (
    <CategoryLandingPage
      cards={[
        {
          description: getLabel("admin.landing.securityJournal"),
          icon: <TableRowsIcon />,
          path: "/logging/journal",
          title: getLabel("navigation.Journal"),
        },
        {
          description: getLabel("admin.logFiles.summary"),
          icon: <FolderOpenIcon />,
          path: "/logging/files",
          title: getLabel("navigation.Log Files"),
        },
        {
          description: getLabel("admin.logAudit.summary"),
          icon: <FactCheckIcon />,
          path: "/logging/automated-audit",
          title: getLabel("navigation.Automated Audit"),
        },
      ]}
      summary={getLabel("admin.logFiles.landing")}
      title={getLabel("navigation.Logging")}
    />
  );
};
