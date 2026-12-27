import { useLanguage } from "@lite-nas/language";
import AddIcon from "@mui/icons-material/Add";
import DeleteOutlineIcon from "@mui/icons-material/DeleteOutline";
import RefreshIcon from "@mui/icons-material/Refresh";
import SearchIcon from "@mui/icons-material/Search";
import {
  Alert,
  Button,
  Chip,
  CircularProgress,
  IconButton,
  InputAdornment,
  Paper,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from "@mui/material";
import { useCallback, useEffect, useState } from "react";
import {
  type InventoryEntry,
  type InventorySnapshot,
  managementRequest,
  type Operation,
  type View,
} from "./api";
import { AddDialog, DeleteDialog } from "./Dialogs";

type InventoryState =
  | { status: "loading" }
  | { status: "unavailable" }
  | { status: "ready"; snapshot: InventorySnapshot };

/** Loads a fresh snapshot through the gateway whenever a view opens or refreshes. */
function useInventory(view: View) {
  const [inventory, setInventory] = useState<InventoryState>({ status: "loading" });
  const refresh = useCallback(
    async (signal?: AbortSignal) => {
      setInventory({ status: "loading" });
      await managementRequest(view, undefined, signal)
        .then((snapshot) => setInventory({ status: "ready", snapshot }))
        .catch(() => {
          if (!signal?.aborted) setInventory({ status: "unavailable" });
        });
    },
    [view],
  );

  useEffect(() => {
    const controller = new AbortController();
    void refresh(controller.signal);
    return () => controller.abort();
  }, [refresh]);

  return { inventory, refresh };
}

type DialogSelection = { kind: "add" } | { kind: "delete"; entry: InventoryEntry };

/** Provides the same search, refresh, create, and row actions as the Containers workspace. */
export function Workspace({ view }: { view: View }) {
  const { inventory, refresh } = useInventory(view);
  const [search, setSearch] = useState("");
  const actions = useInventoryActions(view, async (kind) => {
    if (kind === "add") setSearch("");
    await refresh();
  });
  const { busy, change, open } = actions;
  return (
    <Stack spacing={2} data-testid={`network-management-${view}`}>
      <Toolbar
        view={view}
        search={search}
        setSearch={setSearch}
        busy={busy || inventory.status === "loading"}
        refresh={() => void refresh()}
        add={() => open({ kind: "add" })}
      />
      <OperationResult change={change} />
      <Inventory
        inventory={inventory}
        search={search}
        busy={busy}
        remove={(entry) => open({ kind: "delete", entry })}
      />
      <InventoryDialog view={view} actions={actions} />
    </Stack>
  );
}

type Change = "working" | "completed" | "failed" | "rule_already_present" | "rule_already_absent";

/** Tracks a selected inventory action and refreshes the list after it succeeds. */
function useInventoryActions(view: View, refresh: (kind: Operation["kind"]) => Promise<void>) {
  const [dialog, setDialog] = useState<DialogSelection>();
  const [change, setChange] = useState<Change>();
  const busy = change === "working";

  const open = (next: DialogSelection) => {
    setChange(undefined);
    setDialog(next);
  };
  const cancel = () => setDialog(undefined);
  const apply = async (operation: Operation) => {
    setChange("working");
    await managementRequest(view, operation)
      .then(({ output }) => {
        setChange(changeOutcome(output));
        cancel();
        return refresh(operation.kind);
      })
      .catch(() => setChange("failed"));
  };
  return { dialog, busy, change, open, cancel, apply };
}

/** Maps a confirmed backend result into a localized notification. */
function changeOutcome(output?: string): Change {
  if (output === "rule_already_present" || output === "rule_already_absent") return output;
  return "completed";
}

/** Distinguishes a new change from an already satisfied firewall request. */
function OperationResult({ change }: { change?: Change }) {
  const { getLabel } = useLanguage();
  switch (change) {
    case "completed":
      return <Alert severity="success">{getLabel("networkManagement.completed")}</Alert>;
    case "rule_already_present":
      return <Alert severity="info">{getLabel("networkManagement.ruleAlreadyPresent")}</Alert>;
    case "rule_already_absent":
      return <Alert severity="info">{getLabel("networkManagement.ruleAlreadyAbsent")}</Alert>;
    default:
      return null;
  }
}

/** Renders the selected add or delete modal. */
function InventoryDialog({
  view,
  actions,
}: {
  view: View;
  actions: ReturnType<typeof useInventoryActions>;
}) {
  const { dialog, busy, change, cancel, apply } = actions;
  if (!dialog) return null;
  const props = { view, busy, failed: change === "failed", cancel, apply };
  return dialog.kind === "add" ? (
    <AddDialog {...props} />
  ) : (
    <DeleteDialog {...props} entry={dialog.entry} />
  );
}

interface ToolbarProps {
  view: View;
  search: string;
  setSearch: (value: string) => void;
  busy: boolean;
  refresh: () => void;
  add: () => void;
}

/** Renders inventory controls independently of the current list contents. */
function Toolbar({ view, search, setSearch, busy, refresh, add }: ToolbarProps) {
  const { getLabel } = useLanguage();
  const refreshLabel = getLabel("networkManagement.refresh");
  return (
    <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
      <TextField
        label={getLabel(`networkManagement.${view}Search`)}
        size="small"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
        data-testid="network-management-search"
        sx={{ flex: 1, minWidth: 180, maxWidth: 480 }}
        slotProps={{
          input: {
            startAdornment: (
              <InputAdornment position="start">
                <SearchIcon />
              </InputAdornment>
            ),
          },
        }}
      />
      <Tooltip title={refreshLabel}>
        <span>
          <IconButton aria-label={refreshLabel} disabled={busy} onClick={refresh}>
            <RefreshIcon />
          </IconButton>
        </span>
      </Tooltip>
      <Button startIcon={<AddIcon />} variant="contained" disabled={busy} onClick={add}>
        {getLabel(`networkManagement.${view}Add`)}
      </Button>
    </Stack>
  );
}

interface InventoryProps {
  inventory: InventoryState;
  search: string;
  busy: boolean;
  remove: (entry: InventoryEntry) => void;
}

/** Shows loading and error states independently from the host rows. */
function Inventory({ inventory, search, busy, remove }: InventoryProps) {
  const { getLabel } = useLanguage();
  if (inventory.status === "unavailable") {
    return <Alert severity="error">{getLabel("networkManagement.inventoryUnavailable")}</Alert>;
  }
  if (inventory.status === "loading") {
    return <CircularProgress aria-label={getLabel("networkManagement.loading")} />;
  }
  return <EntryList snapshot={inventory.snapshot} search={search} busy={busy} remove={remove} />;
}

interface EntryListProps extends Omit<InventoryProps, "inventory"> {
  snapshot: InventorySnapshot;
}

/** Filters the host snapshot locally by every visible field. */
function EntryList({ snapshot, search, busy, remove }: EntryListProps) {
  const { getLabel } = useLanguage();
  const query = search.trim().toLocaleLowerCase();
  const rows = inventoryEntries(snapshot).filter((entry) =>
    `${entry.label} ${entry.detail ?? ""}`.toLocaleLowerCase().includes(query),
  );
  return (
    <Stack spacing={1.5}>
      {snapshot.firewall_status && (
        <Chip
          sx={{ alignSelf: "flex-start" }}
          color={snapshot.firewall_status === "active" ? "success" : "default"}
          label={getLabel(`networkManagement.firewallStatus.${snapshot.firewall_status}`)}
        />
      )}
      {rows.length === 0 && (
        <Typography color="text.secondary">
          {getLabel(query ? "networkManagement.noMatches" : "networkManagement.empty")}
        </Typography>
      )}
      {rows.map((entry, index) => (
        <EntryCard
          key={`${entry.label}:${entry.detail}:${index}`}
          entry={entry}
          busy={busy}
          remove={remove}
        />
      ))}
    </Stack>
  );
}

/** Keeps text-only inventory from a previous gateway readable during upgrades. */
function inventoryEntries(snapshot: InventorySnapshot): InventoryEntry[] {
  if (snapshot.entries || snapshot.firewall_status) return snapshot.entries ?? [];
  return (snapshot.output?.split("\n") ?? []).filter(Boolean).map((label) => ({ label }));
}

/** Shows one route or firewall rule with a delete button for supported rows. */
function EntryCard({
  entry,
  busy,
  remove,
}: Omit<InventoryProps, "inventory" | "search"> & { entry: InventoryEntry }) {
  const { getLabel } = useLanguage();
  const label = getLabel("networkManagement.delete");
  return (
    <Paper variant="outlined" sx={{ p: 2 }} data-test-class="network-management-entry">
      <Stack direction="row" justifyContent="space-between" alignItems="center" gap={1.5}>
        <Stack minWidth={0}>
          <Typography component="h2" variant="subtitle1" sx={{ overflowWrap: "anywhere" }}>
            {entry.label}
          </Typography>
          {entry.detail && (
            <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: "anywhere" }}>
              {entry.detail}
            </Typography>
          )}
        </Stack>
        {(entry.route || entry.rule) && (
          <Tooltip title={label}>
            <span>
              <IconButton
                aria-label={`${label}: ${entry.label}`}
                disabled={busy}
                color="error"
                onClick={() => remove(entry)}
              >
                <DeleteOutlineIcon />
              </IconButton>
            </span>
          </Tooltip>
        )}
      </Stack>
    </Paper>
  );
}
