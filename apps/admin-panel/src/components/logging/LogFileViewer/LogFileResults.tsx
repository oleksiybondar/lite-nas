import { type LogEntry, PagedLogEntries } from "@components/logging/LogEntriesTable";
import { useLanguage } from "@lite-nas/language";
import { Alert, LinearProgress, Typography } from "@mui/material";
import type { ReactElement } from "react";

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
}: {
  data: LogEntry[] | undefined;
  error: Error | null;
  loading: boolean;
  search: string;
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
      <Typography color="text.secondary">{getLabel("admin.logFiles.recent")}</Typography>
      {data.length === 0 ? (
        <Typography>{getLabel("admin.logFiles.empty")}</Typography>
      ) : (
        <PagedLogEntries key={search} entries={data} name="log-file" search={search} />
      )}
    </>
  );
};
