import { type LogEntry, logLevels } from "@components/logging/LogEntriesTable";
import { useApi } from "@hooks/useApi";
import { fileServicePath } from "@lite-nas/file-browser";
import { useLanguage } from "@lite-nas/language";
import { Button, Stack, TextField, Typography } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { type ReactElement, useState } from "react";
import { parseLog, readLogTail } from "./helpers";
import { LogFileResults } from "./LogFileResults";
import { LogFileSelect } from "./LogFileSelect";
import { isLogPath, logFormats } from "./sources";

/** Matches a normalized search term and selected severity against a loaded row. */
function matchesEntry(entry: LogEntry, term: string, level: string): boolean {
  return (
    (!level || entry.level === level) &&
    [entry.time, entry.source, entry.level, entry.message].some((value) =>
      value.toLowerCase().includes(term),
    )
  );
}

const paths = Object.keys(logFormats)
  .sort()
  .map((path) => [path, path] as const);

/** Uses the authenticated File Service pipeline for a registered path only. */
function useLogFile(path: string) {
  const { get } = useApi();
  return useQuery({
    queryKey: ["log-file", path],
    enabled: isLogPath(path),
    retry: false,
    gcTime: 0,
    refetchOnWindowFocus: false,
    queryFn: async () => {
      if (!isLogPath(path)) throw new Error("failed");
      const response = await get(fileServicePath("/f", path))
        .header("Range", "bytes=-524288")
        .execute();
      return parseLog(await readLogTail(response), logFormats[path]);
    },
  });
}

/** Provides the localized choices for severity filtering. */
function useLogLevelOptions() {
  const { getLabel } = useLanguage();
  return [
    ["", getLabel("admin.logFiles.allLevels")],
    ...logLevels.map((value) => [value, getLabel(`admin.logFiles.${value}`)] as const),
  ] as const;
}

/** Loads the selected registered file and applies the viewer controls. */
export const LogFileViewer = (): ReactElement => {
  const { getLabel } = useLanguage();
  const [path, setPath] = useState("");
  const [search, setSearch] = useState("");
  const [level, setLevel] = useState("");
  const query = useLogFile(path);
  const term = search.trim().toLowerCase();
  const results = query.data?.filter((entry) => matchesEntry(entry, term, level));
  const levels = useLogLevelOptions();

  return (
    <Stack spacing={2} data-testid="log-files-page">
      <Typography variant="h1" data-testid="log-files-title">
        {getLabel("navigation.Log Files")}
      </Typography>
      <Stack direction={{ xs: "column", md: "row" }} spacing={2}>
        <LogFileSelect
          name="log-file"
          label={getLabel("admin.logFiles.file")}
          value={path}
          choices={paths}
          onChange={setPath}
        />
        <TextField
          name="log-search"
          label={getLabel("admin.logFiles.search")}
          value={search}
          data-testid="log-file-search"
          onChange={(event) => setSearch(event.target.value)}
        />
        <LogFileSelect
          name="log-file-level"
          label={getLabel("admin.logFiles.level")}
          value={level}
          choices={levels}
          onChange={setLevel}
        />
        <Button
          variant="outlined"
          data-testid="log-file-refresh"
          disabled={!path || query.isFetching}
          onClick={() => void query.refetch()}
        >
          {getLabel("admin.logFiles.refresh")}
        </Button>
      </Stack>
      <LogFileResults
        key={path}
        data={results}
        error={query.error}
        loading={query.isFetching}
        search={term}
      />
    </Stack>
  );
};
