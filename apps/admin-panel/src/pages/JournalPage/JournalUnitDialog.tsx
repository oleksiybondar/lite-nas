import { PagedLogEntries } from "@components/logging/LogEntriesTable";
import { useLanguage } from "@lite-nas/language";
import {
  Alert,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  LinearProgress,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import { type ReactElement, useState } from "react";
import { journalLogEntry } from "./helpers";
import { useJournalUnitEntries } from "./useJournalUnitEntries";

/** Opens the selected service and searches the loaded entries locally. */
export const JournalUnitDialog = ({
  unit,
  onClose,
}: {
  unit: string;
  onClose: () => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const { entries, loading, failed, hasMore, loadMore } = useJournalUnitEntries(unit);
  const [search, setSearch] = useState("");
  const term = search.trim().toLowerCase();
  const matching = entries.filter((entry) => entry.message.toLowerCase().includes(term));

  return (
    <Dialog open onClose={onClose} fullWidth maxWidth="lg" data-testid="journal-unit-dialog">
      <DialogTitle>{unit}</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ pt: 1 }}>
          <TextField
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            label={getLabel("admin.journal.searchLoaded")}
            data-testid="journal-unit-search"
          />
          {loading && <LinearProgress aria-label={getLabel("common.loading")} />}
          {failed && <Alert severity="error">{getLabel("admin.journal.loadFailed")}</Alert>}
          {!loading && !failed && matching.length === 0 && (
            <Typography>{getLabel("admin.journal.empty")}</Typography>
          )}
          {matching.length > 0 && (
            <PagedLogEntries
              key={term}
              entries={matching.map((entry) => journalLogEntry(entry, getLabel))}
              name="journal"
              search={term}
            />
          )}
          {hasMore && (
            <Button data-testid="journal-unit-load-older" disabled={loading} onClick={loadMore}>
              {getLabel("admin.journal.loadOlder")}
            </Button>
          )}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>{getLabel("admin.journal.close")}</Button>
      </DialogActions>
    </Dialog>
  );
};
