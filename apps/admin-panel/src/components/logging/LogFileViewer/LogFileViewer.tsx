import { logLevels, matchesLogEntry } from "@components/logging/LogEntriesTable";
import { LogSearchField } from "@components/logging/LogSearchField";
import { useApi } from "@hooks/useApi";
import { fileServicePath } from "@lite-nas/file-browser";
import { useLanguage } from "@lite-nas/language";
import { Button, Stack, Typography } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { type ReactElement, useState } from "react";
import { Link } from "react-router-dom";
import { parseLog, readLogTail } from "./helpers";
import { LogFileResults } from "./LogFileResults";
import { LogFileSelect } from "./LogFileSelect";
import { isActiveLog } from "./log-path";
import { logFormat } from "./sources";

/** Uses the authenticated File Service pipeline for a registered path only. */
function useLogFile(path: string) {
  const { get } = useApi();
  return useQuery({
    queryKey: ["log-file", path],
    enabled: isActiveLog(path),
    retry: false,
    gcTime: 0,
    refetchOnWindowFocus: false,
    queryFn: async () => {
      if (!isActiveLog(path)) throw new Error("failed");
      const response = await get(fileServicePath("/f", path))
        .header("Range", "bytes=-524288")
        .execute();
      return parseLog(await readLogTail(response), logFormat(path));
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
export const LogFileViewer = ({ path }: { path: string }): ReactElement => {
  const { getLabel } = useLanguage();
  const [search, setSearch] = useState("");
  const [level, setLevel] = useState("");
  const query = useLogFile(path);
  const term = search.trim().toLowerCase();
  const results = query.data?.filter(
    (entry) => (!level || entry.level === level) && matchesLogEntry(entry, term),
  );
  const levels = useLogLevelOptions();

  return (
    <Stack spacing={2} data-testid="log-file-detail">
      <Button
        component={Link}
        to="/logging/files"
        sx={{ alignSelf: "start" }}
        data-testid="log-file-back"
      >
        {getLabel("navigation.Log Files")}
      </Button>
      <Typography variant="h1" sx={{ overflowWrap: "anywhere" }}>
        {path}
      </Typography>
      <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
        <LogSearchField
          label={getLabel("admin.logFiles.search")}
          value={search}
          testId="log-file-search"
          onChange={setSearch}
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
          disabled={!isActiveLog(path) || query.isFetching}
          onClick={() => void query.refetch()}
        >
          {getLabel("admin.logFiles.refresh")}
        </Button>
      </Stack>
      <LogFileResults
        key={`${path}:${level}`}
        data={results}
        error={query.error}
        loading={query.isFetching}
        search={term}
        format={logFormat(path)}
      />
    </Stack>
  );
};
