import { useLanguage } from "@lite-nas/language";
import FolderSharedOutlinedIcon from "@mui/icons-material/FolderSharedOutlined";
import TableRowsOutlinedIcon from "@mui/icons-material/TableRowsOutlined";
import ViewAgendaOutlinedIcon from "@mui/icons-material/ViewAgendaOutlined";
import {
  Button,
  Card,
  CardActionArea,
  CardContent,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  ToggleButton,
  ToggleButtonGroup,
  Typography,
} from "@mui/material";
import type { nfsExportSchema, smbShareSchema } from "@schemas/sharing";
import { type ReactElement, useId, useState } from "react";
import type { z } from "zod";

type Entry = z.infer<typeof smbShareSchema> | z.infer<typeof nfsExportSchema>;

type Protocol = "cifs" | "nfs";
type Labels = ReturnType<typeof useLanguage>["getLabel"];
type InventoryViewProps = {
  entries: Entry[];
  showPath: boolean;
  onSelect: (entry: Entry) => void;
};
type EntryViewProps = Omit<InventoryViewProps, "entries"> & { entry: Entry };

/** Resolves the name shown for a share or export. */
const entryName = (entry: Entry): string => ("name" in entry ? entry.name : entry.pseudo);

/** Labels the entry's read-only or read-write access. */
function entryMode(entry: Entry, getLabel: Labels): string {
  return getLabel(entry.read_only ? "sharing.readOnly" : "sharing.readWrite");
}

/** Formats the entry's guest, user, or client access list. */
function entryAccess(entry: Entry, getLabel: Labels): string {
  if ("clients" in entry) return entry.clients.join(", ") || getLabel("sharing.allClients");
  if (entry.guest) return getLabel("sharing.publicGuest");
  return entry.users.join(", ") || getLabel("sharing.noUsers");
}

/** Labels the entry's user or client access list. */
function accessHeading(protocol: Protocol, getLabel: Labels): string {
  return getLabel(protocol === "cifs" ? "sharing.shareUsers" : "sharing.clientAccess");
}

/** Displays one clickable share card. */
function InventoryCard({ entry, showPath, onSelect }: EntryViewProps): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Card variant="outlined" data-test-class="sharing-card" data-test-name={entryName(entry)}>
      <CardActionArea onClick={() => onSelect(entry)}>
        <CardContent>
          <Stack direction="row" spacing={1.5} alignItems="flex-start">
            <FolderSharedOutlinedIcon color="action" />
            <Stack spacing={1} sx={{ minWidth: 0 }}>
              <Typography variant="h6" component="h2" sx={{ overflowWrap: "anywhere" }}>
                {entryName(entry)}
              </Typography>
              {showPath && (
                <Typography
                  variant="body2"
                  color="text.secondary"
                  sx={{ overflowWrap: "anywhere" }}
                >
                  {entry.path}
                </Typography>
              )}
              <Stack direction="row" gap={1} flexWrap="wrap" alignItems="center">
                <Chip size="small" label={entryMode(entry, getLabel)} />
                <Typography variant="body2" sx={{ overflowWrap: "anywhere" }}>
                  {entryAccess(entry, getLabel)}
                </Typography>
              </Stack>
            </Stack>
          </Stack>
        </CardContent>
      </CardActionArea>
    </Card>
  );
}

/** Displays the share cards. */
function InventoryCards({ entries, showPath, onSelect }: InventoryViewProps): ReactElement {
  return (
    <Stack spacing={1.5} data-testid="sharing-cards">
      {entries.map((entry) => (
        <InventoryCard
          key={entryName(entry)}
          entry={entry}
          showPath={showPath}
          onSelect={onSelect}
        />
      ))}
    </Stack>
  );
}

/** Labels the columns visible in the share table. */
function InventoryTableHead({
  protocol,
  showPath,
}: {
  protocol: Protocol;
  showPath: boolean;
}): ReactElement {
  const { getLabel } = useLanguage();
  const entryTitle = getLabel(protocol === "cifs" ? "sharing.name" : "sharing.pseudo");
  const accessTitle = accessHeading(protocol, getLabel);
  return (
    <TableHead>
      <TableRow>
        {[
          entryTitle,
          ...(showPath ? [getLabel("sharing.path")] : []),
          getLabel("sharing.accessMode"),
          accessTitle,
        ].map((label) => (
          <TableCell key={label} scope="col">
            {label}
          </TableCell>
        ))}
        <TableCell align="right" scope="col">
          {getLabel("sharing.actions")}
        </TableCell>
      </TableRow>
    </TableHead>
  );
}

/** Displays one share and its details action. */
function InventoryTableRow({ entry, showPath, onSelect }: EntryViewProps): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <TableRow hover data-test-class="sharing-table-row" data-test-name={entryName(entry)}>
      <TableCell component="th" scope="row">
        {entryName(entry)}
      </TableCell>
      {showPath && <TableCell>{entry.path}</TableCell>}
      <TableCell>{entryMode(entry, getLabel)}</TableCell>
      <TableCell>{entryAccess(entry, getLabel)}</TableCell>
      <TableCell align="right">
        <Button size="small" onClick={() => onSelect(entry)}>
          {getLabel("sharing.details")}
        </Button>
      </TableCell>
    </TableRow>
  );
}

/** Displays the share inventory as a table. */
function InventoryTable({
  entries,
  showPath,
  onSelect,
  protocol,
}: InventoryViewProps & { protocol: Protocol }): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <TableContainer component={Paper} variant="outlined" data-testid="sharing-table">
      <Table size="small" sx={{ minWidth: 560 }} aria-label={getLabel("sharing.table")}>
        <InventoryTableHead protocol={protocol} showPath={showPath} />
        <TableBody>
          {entries.map((entry) => (
            <InventoryTableRow
              key={entryName(entry)}
              entry={entry}
              showPath={showPath}
              onSelect={onSelect}
            />
          ))}
        </TableBody>
      </Table>
    </TableContainer>
  );
}

/** Displays the selected share’s access details. */
function ShareDetails({
  selected,
  showPath,
  protocol,
  onClose,
}: {
  selected: Entry;
  showPath: boolean;
  protocol: Protocol;
  onClose: () => void;
}): ReactElement {
  const { getLabel } = useLanguage();
  const detailTitleId = useId();
  const accessTitle = accessHeading(protocol, getLabel);
  return (
    <Dialog
      open
      onClose={onClose}
      aria-labelledby={detailTitleId}
      maxWidth="sm"
      fullWidth
      data-testid="sharing-details-dialog"
    >
      <DialogTitle id={detailTitleId}>{entryName(selected)}</DialogTitle>
      <DialogContent dividers>
        <Stack component="dl" spacing={0.5} sx={{ m: 0, overflowWrap: "anywhere" }}>
          {[
            ...(showPath ? [[getLabel("sharing.path"), selected.path]] : []),
            [getLabel("sharing.accessMode"), entryMode(selected, getLabel)],
            [accessTitle, entryAccess(selected, getLabel)],
          ].map(([label, value]) => (
            <Stack key={label} spacing={0.25}>
              <Typography component="dt" color="text.secondary" variant="body2">
                {label}
              </Typography>
              <Typography component="dd" sx={{ m: 0 }}>
                {value}
              </Typography>
            </Stack>
          ))}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>{getLabel("sharing.close")}</Button>
      </DialogActions>
    </Dialog>
  );
}

/** Shows the same share inventory in clickable cards or an action table. */
export const SharingInventory = ({
  entries,
  protocol,
  showPath = true,
}: {
  entries: Entry[];
  protocol: "cifs" | "nfs";
  showPath?: boolean;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const [view, setView] = useState<"cards" | "table">("cards");
  const [selected, setSelected] = useState<Entry>();

  if (entries.length === 0) {
    return (
      <Paper variant="outlined" sx={{ p: 2 }}>
        <Typography>{getLabel("sharing.empty")}</Typography>
      </Paper>
    );
  }

  return (
    <Stack spacing={1.5}>
      <ToggleButtonGroup
        size="small"
        exclusive
        value={view}
        onChange={(_, next: "cards" | "table" | null) => {
          if (next) setView(next);
        }}
        aria-label={getLabel("sharing.view")}
        data-testid="sharing-inventory-view"
      >
        <ToggleButton value="cards">
          <ViewAgendaOutlinedIcon sx={{ mr: 1 }} />
          {getLabel("sharing.cards")}
        </ToggleButton>
        <ToggleButton value="table">
          <TableRowsOutlinedIcon sx={{ mr: 1 }} />
          {getLabel("sharing.table")}
        </ToggleButton>
      </ToggleButtonGroup>
      {view === "cards" ? (
        <InventoryCards entries={entries} showPath={showPath} onSelect={setSelected} />
      ) : (
        <InventoryTable
          entries={entries}
          showPath={showPath}
          onSelect={setSelected}
          protocol={protocol}
        />
      )}
      {selected && (
        <ShareDetails
          selected={selected}
          showPath={showPath}
          protocol={protocol}
          onClose={() => setSelected(undefined)}
        />
      )}
    </Stack>
  );
};
