import { LanguageSelector, useLanguage } from "@lite-nas/language";
import { Alert, Box, Button, CircularProgress, Stack, Typography } from "@mui/material";
import { type ReactElement, useCallback, useEffect, useState } from "react";
import { canManageZFS, listItems } from "./api";
import type { ZFSItem, ZFSView } from "./schemas";
import { ZFSCreateDialog } from "./ZFSCreateDialog";
import { ZFSInventory } from "./ZFSInventory";
import { ZFSSettingsDialog } from "./ZFSSettingsDialog";

/** Maps one route segment to its ZFS kind. */
const kindForView: Record<ZFSView, ZFSItem["kind"]> = {
  pools: "pool",
  datasets: "dataset",
  volumes: "volume",
  snapshots: "snapshot",
};

/** Loads all ZFS objects and exposes one refresh action. */
const useInventory = (access: "checking" | "allowed" | "denied") => {
  const { getLabel } = useLanguage();
  const [items, setItems] = useState<ZFSItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const refresh = useCallback(async () => {
    setLoading(true);
    try {
      setItems(await listItems());
      setError("");
    } catch {
      setError(getLabel("zfs.loadFailed"));
    } finally {
      setLoading(false);
    }
  }, [getLabel]);
  useEffect(() => {
    if (access === "allowed") void refresh();
  }, [access, refresh]);
  return { items, loading, error, setError, refresh };
};

/** Resolves the current user's ZFS management permission once. */
const useAccess = (): "checking" | "allowed" | "denied" => {
  const [access, setAccess] = useState<"checking" | "allowed" | "denied">("checking");
  useEffect(() => {
    let active = true;
    const setIfActive = (next: "allowed" | "denied") => {
      if (active) setAccess(next);
    };
    void canManageZFS()
      .then((allowed) => setIfActive(allowed ? "allowed" : "denied"))
      .catch(() => setIfActive("denied"));
    return () => {
      active = false;
    };
  }, []);
  return access;
};

/** Displays the route title, refresh action, and language selector. */
const WorkspaceHeader = ({
  view,
  canRefresh,
  loading,
  refresh,
}: {
  view: ZFSView;
  canRefresh: boolean;
  loading: boolean;
  refresh: () => Promise<void>;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Box sx={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 2 }}>
      <Typography variant="h4" data-testid="zfs-manager-title">
        {getLabel(`zfs.${view}`)}
      </Typography>
      <LanguageSelector />
      {canRefresh && (
        <Button onClick={() => void refresh()} disabled={loading}>
          {getLabel("zfs.refresh")}
        </Button>
      )}
    </Box>
  );
};

/** Shows role-protected ZFS inventory and its create and settings dialogs. */
export const Workspace = ({ view }: { view: ZFSView }): ReactElement => {
  const { getLabel } = useLanguage();
  const access = useAccess();
  const { items, loading, error, setError, refresh } = useInventory(access);
  const [creating, setCreating] = useState(false);
  const [settingItem, setSettingItem] = useState<ZFSItem | null>(null);
  return (
    <Stack spacing={2} sx={{ p: 2 }} data-testid="zfs-manager-app">
      <WorkspaceHeader
        view={view}
        canRefresh={access === "allowed"}
        loading={loading}
        refresh={refresh}
      />
      {access === "checking" && <CircularProgress aria-label={getLabel("zfs.loading")} />}
      {access === "denied" && <Alert severity="error">{getLabel("zfs.forbidden")}</Alert>}
      {error && (
        <Alert severity="error" onClose={() => setError("")}>
          {error}
        </Alert>
      )}
      {access === "allowed" && (
        <>
          <Button
            variant="contained"
            onClick={() => setCreating(true)}
            data-testid="zfs-create-button"
          >
            {getLabel("zfs.create")}
          </Button>
          {loading && <CircularProgress aria-label={getLabel("zfs.loading")} />}
          <ZFSInventory
            items={items}
            kind={kindForView[view]}
            loading={loading}
            refresh={refresh}
            setError={setError}
            onSettings={setSettingItem}
          />
        </>
      )}
      <ZFSCreateDialog
        open={creating}
        onClose={() => setCreating(false)}
        kind={kindForView[view]}
        view={view}
        refresh={refresh}
        setError={setError}
      />
      <ZFSSettingsDialog
        item={settingItem}
        onClose={() => setSettingItem(null)}
        refresh={refresh}
        setError={setError}
      />
    </Stack>
  );
};
