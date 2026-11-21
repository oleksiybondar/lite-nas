import { useLanguage } from "@lite-nas/language";
import { Box, Button, Card, CardActions, CardContent, Typography } from "@mui/material";
import type { ReactElement } from "react";
import { deleteItem } from "./api";
import type { ZFSItem } from "./schemas";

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
    <Card key={item.name} data-test-class="zfs-item" data-test-name={item.name}>
      <CardContent>
        <Typography variant="h6" sx={{ overflowWrap: "anywhere" }}>
          {item.name}
        </Typography>
        <Typography>
          {getLabel("zfs.used")}: {item.used}
        </Typography>
        {item.available !== "-" && (
          <Typography>
            {getLabel("zfs.available")}: {item.available}
          </Typography>
        )}
        {item.health && (
          <Typography>
            {getLabel("zfs.health")}: {item.health}
          </Typography>
        )}
        {item.mountpoint !== "-" && item.mountpoint && (
          <Typography>
            {getLabel("zfs.mountpoint")}: {item.mountpoint}
          </Typography>
        )}
        {item.volsize !== "-" && item.volsize && (
          <Typography>
            {getLabel("zfs.size")}: {item.volsize}
          </Typography>
        )}
      </CardContent>
      <CardActions>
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
          gridTemplateColumns: "repeat(auto-fill, minmax(min(100%, 300px), 1fr))",
        }}
      >
        {visible.map((item) => (
          <InventoryCard key={item.name} item={item} remove={remove} onSettings={onSettings} />
        ))}
      </Box>
    </>
  );
};
