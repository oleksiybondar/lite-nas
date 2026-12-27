import { readLoggingPageSize } from "@helpers/logging-settings";
import { useLanguage } from "@lite-nas/language";
import { Alert, CardActionArea, LinearProgress, Paper, Stack, Typography } from "@mui/material";
import { type ReactElement, type ReactNode, useState } from "react";
import { Link } from "react-router-dom";
import { LogPagination } from "./LogPagination";
import { LogSearchField } from "./LogSearchField";

/** Shows a searchable, paginated inventory of links to loaded log sources. */
export const LogSourceCards = ({
  sources,
  to,
  name,
  pending,
  error,
  actions,
}: {
  sources: readonly string[];
  to: (source: string) => string;
  name: "log-file" | "journal-service";
  pending: boolean;
  error: string;
  actions: ReactNode;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const pageSize = readLoggingPageSize();
  const term = search.trim().toLowerCase();
  const matches = sources.filter((source) => source.toLowerCase().includes(term));
  const currentPage = Math.min(page, Math.max(0, Math.ceil(matches.length / pageSize) - 1));

  return (
    <Stack spacing={2} data-testid={`${name}-list`}>
      <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
        <LogSearchField
          value={search}
          label={getLabel("admin.logFiles.searchSources")}
          testId={`${name}-source-search`}
          onChange={(value) => {
            setSearch(value);
            setPage(0);
          }}
        />
        {actions}
      </Stack>
      {pending && <LinearProgress aria-label={getLabel("common.loading")} />}
      {error && <Alert severity="error">{error}</Alert>}
      {!pending && !error && matches.length === 0 && (
        <Typography>{getLabel("admin.logFiles.noSources")}</Typography>
      )}
      <Stack spacing={1.5}>
        {matches.slice(currentPage * pageSize, (currentPage + 1) * pageSize).map((source) => (
          <Paper key={source} variant="outlined">
            <CardActionArea
              component={Link}
              to={to(source)}
              data-test-class={`${name}-card`}
              data-test-name={source}
              sx={{ p: 2 }}
            >
              <Typography variant="h6" sx={{ overflowWrap: "anywhere" }}>
                {source}
              </Typography>
            </CardActionArea>
          </Paper>
        ))}
      </Stack>
      <LogPagination
        count={matches.length}
        page={currentPage}
        pageSize={pageSize}
        testId={`${name}-source-pagination`}
        onPageChange={setPage}
      />
    </Stack>
  );
};
