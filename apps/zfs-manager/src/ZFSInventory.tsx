import { useLanguage } from "@lite-nas/language";
import {
  Box,
  Button,
  Card,
  CardActions,
  CardContent,
  LinearProgress,
  Stack,
  Typography,
} from "@mui/material";
import type { ReactElement } from "react";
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
    pool: [
      { label: getLabel("zfs.available"), value: formatZFSSize(item.available) },
      { label: getLabel("zfs.size"), value: formatZFSSize(item.size) },
    ],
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
    { label: getLabel("zfs.used"), value: formatZFSSize(item.used) },
    ...optionalStats[item.kind],
  ];
};

/** Renders compact summary values without changing the item actions. */
const ItemStats = ({ item }: { item: ZFSItem }): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack direction="row" useFlexGap flexWrap="wrap" spacing={2} sx={{ flex: "0 1 auto" }}>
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
    <Stack spacing={0.5} sx={{ flex: "0 1 280px", minWidth: 0 }}>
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
    </Stack>
  );
};

/** Shows pool allocation against its total capacity. */
const PoolUsageBar = ({ item }: { item: ZFSItem }): ReactElement | null => {
  const { getLabel } = useLanguage();
  const total = Number(item.size);
  const used = Number(item.used);
  const available = Number(item.available);
  if (![total, used, available].every(Number.isFinite) || total <= 0) return null;
  const percent = Math.min(100, Math.max(0, (used / total) * 100));
  return (
    <Stack spacing={0.5} sx={{ flex: "1 1 220px", minWidth: 0 }}>
      <LinearProgress
        variant="determinate"
        value={percent}
        aria-label={`${getLabel("zfs.used")}: ${formatZFSSize(item.used)}, ${getLabel("zfs.available")}: ${formatZFSSize(item.available)}`}
      />
      <Typography variant="caption">
        {getLabel("zfs.used")}: {formatZFSSize(item.used)} / {formatZFSSize(item.size)} ·{" "}
        {getLabel("zfs.available")}: {formatZFSSize(item.available)}
      </Typography>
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
    <Card
      data-test-class="zfs-item"
      data-test-name={item.name}
      sx={{
        display: "flex",
        alignItems: "center",
        flexDirection: { xs: "column", md: "row" },
      }}
    >
      <CardContent
        sx={{
          display: "flex",
          flex: "1 1 auto",
          minWidth: 0,
          alignItems: { xs: "stretch", md: "center" },
          flexDirection: { xs: "column", md: "row" },
          gap: 2,
          "&:last-child": { pb: 2 },
        }}
      >
        <ItemMetadata item={item} />
        {item.kind === "pool" && <PoolUsageBar item={item} />}
        <ItemStats item={item} />
        {(item.kind === "dataset" || item.kind === "volume") && <ZFSUsageChart item={item} />}
      </CardContent>
      <CardActions sx={{ flexShrink: 0, alignSelf: { xs: "stretch", md: "center" } }}>
        {item.kind !== "snapshot" && (
          <Button onClick={() => onSettings(item)}>{getLabel("zfs.settings")}</Button>
        )}
        <Button color="error" onClick={() => void remove(item)}>
          {getLabel("zfs.delete")}
        </Button>
      </CardActions>
    </Card>
  );
};

/** Shows objects for the current ZFS view and handles confirmed deletion. */
export const ZFSInventory = ({
  items,
  kind,
  loading,
  refresh,
  setError,
  onSettings,
}: InventoryProps): ReactElement => {
  const { getLabel } = useLanguage();
  const visible = items.filter(
    (item) => item.kind === kind && (kind !== "dataset" || item.name.includes("/")),
  );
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
    <>
      {!loading && visible.length === 0 && <Typography>{getLabel("zfs.empty")}</Typography>}
      <Box
        sx={{
          display: "grid",
          gap: 2,
          gridTemplateColumns: "minmax(0, 1fr)",
        }}
      >
        {visible.map((item) => (
          <InventoryCard key={item.name} item={item} remove={remove} onSettings={onSettings} />
        ))}
      </Box>
    </>
  );
};
