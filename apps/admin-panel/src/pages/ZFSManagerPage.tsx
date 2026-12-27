import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Stack } from "@mui/material";
import type { ReactElement } from "react";

/** Embeds one standalone ZFS view for administrator-equivalent users. */
export const ZFSManagerPage = ({
  view,
}: {
  view: "pools" | "datasets" | "volumes" | "snapshots";
}): ReactElement => {
  const { requireAdmin } = useRbac();
  const { getLabel } = useLanguage();
  if (!requireAdmin()) return <Alert severity="error">{getLabel("zfs.forbidden")}</Alert>;
  return (
    <Stack data-testid="zfs-manager-page">
      <iframe
        title={getLabel(`zfs.${view}`)}
        src={`/apps/zfs-manager/${view}/`}
        data-testid="zfs-manager-frame"
        style={{ width: "100%", minHeight: "70vh", border: 0 }}
      />
    </Stack>
  );
};
