import { matchesLogEntry, PagedLogEntries } from "@components/logging/LogEntriesTable";
import { LogSearchField } from "@components/logging/LogSearchField";
import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Button, LinearProgress, Stack, Typography } from "@mui/material";
import { journalQuerySchema } from "@schemas/management/journal";
import { type ReactElement, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { journalLogEntry } from "./helpers";
import { useJournalUnitEntries } from "./useJournalUnitEntries";

/** Opens the selected service and searches the loaded entries locally. */
export const JournalUnitPage = (): ReactElement | null => {
  const { requireSecurity } = useRbac();
  const { unit } = useParams();
  if (!requireSecurity() || !unit || !journalQuerySchema.shape.unit.safeParse(unit).success)
    return null;
  return <JournalUnitView key={unit} unit={unit} />;
};

/** Displays and searches entries for one validated service unit. */
function JournalUnitView({ unit }: { unit: string }): ReactElement {
  const { getLabel } = useLanguage();
  const { entries, loading, failed, hasMore, loadMore } = useJournalUnitEntries(unit);
  const [search, setSearch] = useState("");
  const term = search.trim().toLowerCase();
  const matching = entries
    .map((entry) => journalLogEntry(entry, getLabel))
    .filter((entry) => matchesLogEntry(entry, term));

  return (
    <Stack spacing={2} data-testid="journal-unit-page">
      <Button
        component={Link}
        to="/logging/journal"
        sx={{ alignSelf: "start" }}
        data-testid="journal-unit-back"
      >
        {getLabel("navigation.Journal")}
      </Button>
      <Typography variant="h1">{unit}</Typography>
      <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
        <LogSearchField
          value={search}
          onChange={setSearch}
          label={getLabel("admin.journal.searchLoaded")}
          testId="journal-unit-search"
        />
        {hasMore && (
          <Button data-testid="journal-unit-load-older" disabled={loading} onClick={loadMore}>
            {getLabel("admin.journal.loadOlder")}
          </Button>
        )}
      </Stack>
      {loading && <LinearProgress aria-label={getLabel("common.loading")} />}
      {failed && <Alert severity="error">{getLabel("admin.journal.loadFailed")}</Alert>}
      {!loading && !failed && matching.length === 0 && (
        <Typography>{getLabel("admin.journal.empty")}</Typography>
      )}
      {matching.length > 0 && (
        <PagedLogEntries key={term} entries={matching} name="journal" search={term} />
      )}
    </Stack>
  );
}
