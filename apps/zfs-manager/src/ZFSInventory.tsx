import { useLanguage } from "@lite-nas/language";
import { readZfsInventoryPageSize } from "@lite-nas/settings";
import DeleteOutlineIcon from "@mui/icons-material/DeleteOutline";
import SearchIcon from "@mui/icons-material/Search";
import SettingsIcon from "@mui/icons-material/Settings";
import {
  IconButton,
  InputAdornment,
  Pagination,
  Paper,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from "@mui/material";
import { type ReactElement, useEffect, useState } from "react";
import { deleteItem } from "./api";
import type { ZFSItem } from "./schemas";
import { formatZFSSize } from "./size";
import { ZFSUsageChart } from "./ZFSUsageChart";

/** Inputs and actions for the selected ZFS inventory. */
type InventoryProps = {
  items: ZFSItem[];
  kind: ZFSItem["kind"];
  loading: boolean;
  refresh: () => Promise<void>;
  setError: (error: string) => void;
  onSettings: (item: ZFSItem) => void;
};

/** Chooses the confirmation text for deleting one ZFS object. */
const deleteConfirmation = (item: ZFSItem, getLabel: (key: string) => string): string =>
  item.kind === "pool" ? getLabel("zfs.confirmDeletePool") : getLabel("zfs.confirmDelete");

/** Produces localized summary values for one inventory card. */
const getItemStats = (
  item: ZFSItem,
  getLabel: (key: string) => string,
): Array<{ label: string; value: string }> => {
  const optionalStats: Record<ZFSItem["kind"], Array<{ label: string; value: string }>> = {
    pool: [{ label: getLabel("zfs.size"), value: formatZFSSize(item.size) }],
    dataset: [],
    volume: [
      ...(item.volsize === "-"
        ? []
        : [{ label: getLabel("zfs.size"), value: formatZFSSize(item.volsize) }]),
      ...(item.properties.volblocksize && item.properties.volblocksize !== "-"
        ? [{ label: getLabel("zfs.blockSize"), value: formatZFSSize(item.properties.volblocksize) }]
        : []),
    ],
    snapshot:
      item.referenced === "-"
        ? []
        : [{ label: getLabel("zfs.referenced"), value: formatZFSSize(item.referenced) }],
  };
  return [
    ...(item.kind === "pool"
      ? []
      : [{ label: getLabel("zfs.used"), value: formatZFSSize(item.used) }]),
    ...optionalStats[item.kind],
  ];
};

/** Renders compact summary values without changing the item actions. */
const ItemStats = ({ item }: { item: ZFSItem }): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack direction="row" useFlexGap flexWrap="wrap" spacing={2}>
      {getItemStats(item, getLabel).map(({ label, value }) => (
        <Typography key={label} variant="body2">
          {label}: {value}
        </Typography>
      ))}
    </Stack>
  );
};

/** Displays optional location and pool-health metadata. */
const ItemMetadata = ({ item }: { item: ZFSItem }): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack spacing={0.5} minWidth={0}>
      <Typography variant="h6" sx={{ overflowWrap: "anywhere" }}>
        {item.name}
      </Typography>
      {item.mountpoint !== "-" && item.mountpoint && (
        <Typography variant="body2" sx={{ overflowWrap: "anywhere" }}>
          {getLabel("zfs.mountpoint")}: {item.mountpoint}
        </Typography>
      )}
      {item.health && item.health !== "-" && (
        <Typography variant="body2">
          {getLabel("zfs.health")}: {item.health}
        </Typography>
      )}
      <ItemStats item={item} />
    </Stack>
  );
};

/** Renders one ZFS object with its details and available actions. */
const InventoryCard = ({
  item,
  remove,
  onSettings,
}: {
  item: ZFSItem;
  remove: (item: ZFSItem) => Promise<void>;
  onSettings: (item: ZFSItem) => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Paper
      variant="outlined"
      data-test-class="zfs-item"
      data-test-name={item.name}
      sx={{
        p: 2,
        display: "grid",
        gridTemplateColumns: {
          xs: "minmax(0, 1fr) auto",
          md: "minmax(0, 280px) minmax(0, 1fr) auto",
        },
        alignItems: "center",
        gap: 1.5,
      }}
    >
      <ItemMetadata item={item} />
      {item.kind !== "snapshot" && <ZFSUsageChart item={item} />}
      <Stack
        direction="row"
        spacing={0.5}
        sx={{ gridColumn: { xs: 2, md: 3 }, gridRow: 1, justifySelf: "end" }}
      >
        {item.kind !== "snapshot" && (
          <Tooltip title={getLabel("zfs.settings")}>
            <IconButton
              aria-label={`${getLabel("zfs.settings")} ${item.name}`}
              onClick={() => onSettings(item)}
            >
              <SettingsIcon />
            </IconButton>
          </Tooltip>
        )}
        <Tooltip title={getLabel("zfs.delete")}>
          <IconButton
            aria-label={`${getLabel("zfs.delete")} ${item.name}`}
            color="error"
            onClick={() => void remove(item)}
          >
            <DeleteOutlineIcon />
          </IconButton>
        </Tooltip>
      </Stack>
    </Paper>
  );
};

/** Filters the loaded list and selects a page of matching items. */
const InventoryControls = ({
  search,
  onSearch,
  page,
  pageCount,
  onPageChange,
}: {
  search: string;
  onSearch: (value: string) => void;
  page: number;
  pageCount: number;
  onPageChange: (page: number) => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack
      direction={{ xs: "column", sm: "row" }}
      alignItems={{ xs: "flex-start", sm: "center" }}
      justifyContent="space-between"
      gap={1.5}
    >
      <TextField
        data-testid="zfs-inventory-search"
        label={getLabel("zfs.search")}
        onChange={(event) => onSearch(event.target.value)}
        size="small"
        type="search"
        value={search}
        sx={{ width: "100%", maxWidth: 480 }}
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
      {pageCount > 1 && (
        <Pagination
          aria-label={getLabel("zfs.pagination")}
          count={pageCount}
          data-testid="zfs-inventory-pagination"
          getItemAriaLabel={(type, itemPage) => {
            if (itemPage === null) return "";
            if (type === "page")
              return getLabel("zfs.goToPage").replace("{page}", String(itemPage));
            return getLabel(`zfs.pageAction.${type}`);
          }}
          onChange={(_, nextPage) => onPageChange(nextPage)}
          page={page}
          size="small"
          siblingCount={0}
        />
      )}
    </Stack>
  );
};

/** Filters objects in the current ZFS view and handles confirmed deletion. */
export const ZFSInventory = ({
  items,
  kind,
  loading,
  refresh,
  setError,
  onSettings,
}: InventoryProps): ReactElement => {
  const { getLabel } = useLanguage();
  const [search, setSearch] = useState("");
  const [requestedPage, setPage] = useState(1);
  const [pageSize] = useState(readZfsInventoryPageSize);
  const query = search.trim().toLowerCase();
  const visible = items.filter(
    (item) =>
      item.kind === kind &&
      (kind !== "dataset" || item.name.includes("/")) &&
      item.name.toLowerCase().includes(query),
  );
  const pageCount = Math.max(1, Math.ceil(visible.length / pageSize));
  const page = Math.min(requestedPage, pageCount);
  const firstIndex = (page - 1) * pageSize;
  const pageItems = visible.slice(firstIndex, firstIndex + pageSize);

  useEffect(() => {
    setPage((currentPage) => Math.min(currentPage, pageCount));
  }, [pageCount]);

  const remove = async (item: ZFSItem) => {
    const confirmation = deleteConfirmation(item, getLabel);
    if (!window.confirm(`${confirmation} ${item.name}?`)) return;
    try {
      await deleteItem(item.kind, item.name);
      await refresh();
    } catch {
      setError(getLabel("zfs.actionFailed"));
    }
  };
  return (
    <Stack spacing={1.5}>
      <InventoryControls
        search={search}
        onSearch={(value) => {
          setSearch(value);
          setPage(1);
        }}
        page={page}
        pageCount={pageCount}
        onPageChange={setPage}
      />
      {!loading && visible.length === 0 && (
        <Typography role="status">{getLabel(query ? "zfs.noMatches" : "zfs.empty")}</Typography>
      )}
      {pageItems.map((item) => (
        <InventoryCard key={item.name} item={item} remove={remove} onSettings={onSettings} />
      ))}
    </Stack>
  );
};
