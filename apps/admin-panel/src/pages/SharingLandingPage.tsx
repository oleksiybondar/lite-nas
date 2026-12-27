import { CategoryLandingPage } from "@components/navigation/CategoryLandingPage";
import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import DnsRoundedIcon from "@mui/icons-material/DnsRounded";
import FolderOpenIcon from "@mui/icons-material/FolderOpen";
import PeopleAltIcon from "@mui/icons-material/PeopleAlt";
import type { ReactElement } from "react";

/** Lists the CIFS tools available to the current user. */
function CifsLanding({ admin }: { admin: boolean }): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <CategoryLandingPage
      title={getLabel("navigation.CIFS")}
      summary={getLabel("sharing.cifsDescription")}
      cards={[
        {
          title: getLabel("navigation.Shares"),
          description: getLabel("sharing.cifsSharesDescription"),
          path: "/sharing/cifs/shares",
          icon: <FolderOpenIcon />,
        },
        {
          title: getLabel("navigation.Users"),
          description: getLabel(
            admin ? "sharing.usersDescription" : "sharing.ownAccountDescription",
          ),
          path: "/sharing/cifs/users",
          icon: <PeopleAltIcon />,
        },
      ]}
    />
  );
}

/** Links signed-in users to their sharing tools. */
export const SharingLandingPage = ({
  section = "sharing",
}: {
  section?: "sharing" | "cifs";
}): ReactElement => {
  const { getLabel } = useLanguage();
  const { requireAdmin } = useRbac();
  const admin = requireAdmin();
  if (section === "cifs") return <CifsLanding admin={admin} />;
  return (
    <CategoryLandingPage
      title={getLabel("navigation.Sharing")}
      summary={getLabel("sharing.summary")}
      cards={[
        {
          title: getLabel("navigation.CIFS"),
          description: getLabel("sharing.cifsDescription"),
          path: "/sharing/cifs",
          icon: <FolderOpenIcon />,
        },
        ...(admin
          ? [
              {
                title: getLabel("navigation.NFS"),
                description: getLabel("sharing.nfsDescription"),
                path: "/sharing/nfs",
                icon: <DnsRoundedIcon />,
              },
            ]
          : []),
      ]}
    />
  );
};
