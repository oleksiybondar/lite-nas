import { type LogEntry, PagedLogEntries } from "@components/logging/LogEntriesTable";
import { useLanguage } from "@lite-nas/language";
import { Alert, Chip, LinearProgress, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";
import type { LogFormat } from "./sources";

const formatNames: Record<LogFormat, string> = {
  rfc5424: "RFC 5424",
  syslog: "Syslog",
  nginxAccess: "nginx access",
  nginxError: "nginx error",
  nats: "NATS",
  samba: "Samba",
  cloudflared: "Cloudflare Tunnel",
};

/** Identifies the configured parser or labels the file as plain text. */
function formatLabel(format: LogFormat | undefined, getLabel: (key: string) => string): string {
  if (!format) return getLabel("admin.logFiles.plainText");
  return getLabel("admin.logFiles.parser").replace("{format}", formatNames[format]);
}

/** Maps known File Service errors to viewer messages. */
function errorLabel(code: string): string {
  if (code === "forbidden" || code === "unavailable") return code;
  return "failed";
}

/** Shows the request state before presenting the currently loaded log rows. */
export const LogFileResults = ({
  data,
  error,
  loading,
  search,
  format,
}: {
  data: LogEntry[] | undefined;
  error: Error | null;
  loading: boolean;
  search: string;
  format: LogFormat | undefined;
}): ReactElement | null => {
  const { getLabel } = useLanguage();
  if (!data && loading) return <LinearProgress aria-label={getLabel("common.loading")} />;
  if (error)
    return (
      <Alert severity="error">{getLabel(`admin.logFiles.${errorLabel(error.message)}`)}</Alert>
    );
  if (!data) return null;
  return (
    <>
      <Stack direction={{ xs: "column", sm: "row" }} spacing={1} alignItems={{ sm: "center" }}>
        <Chip
          size="small"
          variant="outlined"
          data-testid="log-file-format"
          label={formatLabel(format, getLabel)}
          sx={{ alignSelf: "start" }}
        />
        <Typography color="text.secondary">{getLabel("admin.logFiles.recent")}</Typography>
      </Stack>
      {data.length === 0 ? (
        <Typography>{getLabel("admin.logFiles.empty")}</Typography>
      ) : (
        <PagedLogEntries
          key={search}
          entries={data}
          name="log-file"
          search={search}
          raw={format === undefined}
        />
      )}
    </>
  );
};
