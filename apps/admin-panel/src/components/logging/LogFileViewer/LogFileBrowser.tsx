import { LogSourceCards } from "@components/logging/LogSourceCards";
import { useApi } from "@hooks/useApi";
import { useLanguage } from "@lite-nas/language";
import RefreshIcon from "@mui/icons-material/Refresh";
import { Alert, Button, IconButton, Stack, Tooltip, Typography } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { Link } from "react-router-dom";
import { listHostLogs } from "./log-listing";

/** Lists current log files that File Service authorizes for the signed-in user. */
export const LogFileBrowser = (): ReactElement => {
  const { get } = useApi();
  const { getLabel } = useLanguage();
  const files = useQuery({
    queryKey: ["current-host-log-files"],
    gcTime: 0,
    queryFn: () => listHostLogs((path) => get(path).execute()),
  });
  const errorLabel = files.error?.message === "listForbidden" ? "listForbidden" : "listFailed";
  return (
    <Stack spacing={2} data-testid="log-files-page">
      <Typography variant="h1" data-testid="log-files-title">
        {getLabel("navigation.Log Files")}
      </Typography>
      {files.data?.partial && (
        <Alert severity="warning">{getLabel("admin.logFiles.listPartial")}</Alert>
      )}
      <LogSourceCards
        name="log-file"
        sources={files.data?.paths ?? []}
        to={(path) => `/logging/files/view?${new URLSearchParams({ path })}`}
        actions={
          <>
            <Tooltip title={getLabel("admin.logFiles.refresh")}>
              <span>
                <IconButton
                  aria-label={getLabel("admin.logFiles.refresh")}
                  data-testid="log-files-refresh"
                  disabled={files.isFetching}
                  onClick={() => void files.refetch()}
                >
                  <RefreshIcon />
                </IconButton>
              </span>
            </Tooltip>
            <Button
              component={Link}
              to="/preferences/application/logging"
              data-testid="log-files-settings"
            >
              {getLabel("common.settings")}
            </Button>
          </>
        }
        pending={files.isPending}
        error={files.isError ? getLabel(`admin.logFiles.${errorLabel}`) : ""}
      />
    </Stack>
  );
};
