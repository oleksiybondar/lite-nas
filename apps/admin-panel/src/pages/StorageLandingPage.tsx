import { CategoryLandingPage } from "@components/navigation/CategoryLandingPage";
import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import DnsRoundedIcon from "@mui/icons-material/DnsRounded";
import FolderOpenIcon from "@mui/icons-material/FolderOpen";
import HistoryRoundedIcon from "@mui/icons-material/HistoryRounded";
import StorageRoundedIcon from "@mui/icons-material/StorageRounded";
import { Alert } from "@mui/material";
import type { ReactElement } from "react";

/** Introduces the four host ZFS areas under Storage. */
export const StorageLandingPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  const { requireAdmin } = useRbac();
  if (!requireAdmin()) return <Alert severity="error">{getLabel("zfs.forbidden")}</Alert>;

  return (
    <CategoryLandingPage
      cards={[
        {
          description: getLabel("zfs.poolsDescription"),
          icon: <StorageRoundedIcon />,
          path: "/storage/zfs/pools",
          title: getLabel("zfs.pools"),
        },
        {
          description: getLabel("zfs.datasetsDescription"),
          icon: <FolderOpenIcon />,
          path: "/storage/zfs/datasets",
          title: getLabel("zfs.datasets"),
        },
        {
          description: getLabel("zfs.volumesDescription"),
          icon: <DnsRoundedIcon />,
          path: "/storage/zfs/volumes",
          title: getLabel("zfs.volumes"),
        },
        {
          description: getLabel("zfs.snapshotsDescription"),
          icon: <HistoryRoundedIcon />,
          path: "/storage/zfs/snapshots",
          title: getLabel("zfs.snapshots"),
        },
      ]}
      summary={getLabel("zfs.storageIntro")}
      title={getLabel("navigation.Storage")}
    />
  );
};
