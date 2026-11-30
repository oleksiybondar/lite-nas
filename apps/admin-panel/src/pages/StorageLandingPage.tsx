import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Card, CardActionArea, CardContent, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";
import { Link } from "react-router-dom";

/** Introduces the four host ZFS areas under Storage. */
export const StorageLandingPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  const { requireAdmin } = useRbac();
  if (!requireAdmin()) return <Alert severity="error">{getLabel("zfs.forbidden")}</Alert>;
  return (
    <Stack spacing={2} data-testid="storage-landing-page">
      <Typography variant="h4">{getLabel("navigation.Storage")}</Typography>
      <Typography>{getLabel("zfs.storageIntro")}</Typography>
      <Stack spacing={2}>
        {(["pools", "datasets", "volumes", "snapshots"] as const).map((view) => (
          <Card key={view} data-test-class="storage-landing-card" data-test-name={view}>
            <CardActionArea component={Link} to={`/storage/zfs/${view}`}>
              <CardContent>
                <Typography variant="h6">{getLabel(`zfs.${view}`)}</Typography>
                <Typography>{getLabel(`zfs.${view}Description`)}</Typography>
              </CardContent>
            </CardActionArea>
          </Card>
        ))}
      </Stack>
    </Stack>
  );
};
