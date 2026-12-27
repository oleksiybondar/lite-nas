import { useApi } from "@hooks/useApi";
import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import AddIcon from "@mui/icons-material/Add";
import PersonAddAltIcon from "@mui/icons-material/PersonAddAlt";
import RefreshIcon from "@mui/icons-material/Refresh";
import UploadFileIcon from "@mui/icons-material/UploadFile";
import { Alert, Button, CircularProgress, Stack, Typography } from "@mui/material";
import { sharingInventorySchema } from "@schemas/sharing";
import { useQuery } from "@tanstack/react-query";
import { type ReactElement, useState } from "react";
import { NFSImportDialog } from "./NFSImportDialog";
import { SharingEditorDialog } from "./SharingEditorDialog";
import { SharingInventory } from "./SharingInventory";
import { SharingPasswordDialog } from "./SharingPasswordDialog";
import { SharingUsers } from "./SharingUsers";

type Protocol = "cifs" | "nfs";
type SharingPageProps = { protocol: Protocol; view?: "shares" | "users" };
type Inventory = NonNullable<ReturnType<typeof useInventory>["data"]>;

/** Fetches only the authorized protocol inventory. */
function useInventory(protocol: Protocol, admin: boolean) {
  const { get } = useApi();
  const cifs = protocol === "cifs";
  return useQuery({
    queryKey: ["sharing-inventory", protocol, admin],
    gcTime: 0,
    enabled: cifs || admin,
    queryFn: async () => {
      const response = await get(`/api/sharing/${protocol}`).execute();
      if (!response.ok) throw new Error("sharing inventory unavailable");
      const data = sharingInventorySchema.parse(await response.json()).data;
      if (cifs !== "shares" in data) throw new Error("unexpected sharing inventory");
      return data;
    },
  });
}

/** Tracks the dialogs and success feedback for sharing operations. */
function useSharingActions() {
  const [editorOpen, setEditorOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [saved, setSaved] = useState(false);
  const [passwordUser, setPasswordUser] = useState<string>();
  const [passwordSaved, setPasswordSaved] = useState(false);
  return {
    editorOpen,
    setEditorOpen,
    importOpen,
    setImportOpen,
    saved,
    setSaved,
    passwordUser,
    setPasswordUser,
    passwordSaved,
    setPasswordSaved,
  };
}

type Actions = ReturnType<typeof useSharingActions>;

/** Chooses the appropriate inventory page labels for the current role. */
function sharingHeading(cifs: boolean, usersView: boolean, admin: boolean) {
  if (usersView)
    return {
      title: "sharing.cifsUsersTitle",
      description: admin ? "sharing.usersDescription" : "sharing.ownAccountDescription",
    } as const;
  if (cifs)
    return {
      title: "sharing.cifsSharesTitle",
      description: "sharing.cifsSharesDescription",
    } as const;
  return {
    title: "navigation.NFS",
    description: "sharing.nfsDescription",
  } as const;
}

/** Shows the protocol or enrollment page title. */
function SharingHeading({
  cifs,
  usersView,
  admin,
}: {
  cifs: boolean;
  usersView: boolean;
  admin: boolean;
}): ReactElement {
  const { getLabel } = useLanguage();
  const { title, description } = sharingHeading(cifs, usersView, admin);
  return (
    <Stack spacing={0.75}>
      <Typography variant="h4" component="h1">
        {getLabel(title)}
      </Typography>
      <Typography color="text.secondary">{getLabel(description)}</Typography>
    </Stack>
  );
}

type PageView = { protocol: Protocol; admin: boolean; usersView: boolean };
type InventoryQuery = ReturnType<typeof useInventory>;
type PanelProps = PageView & { query: InventoryQuery; actions: Actions };

/** Shows the operations available for this sharing view. */
function SharingToolbar({
  protocol,
  usersView,
  admin,
  query: inventoryQuery,
  actions,
}: PanelProps): ReactElement {
  const { getLabel } = useLanguage();
  const { data: inventory } = inventoryQuery;
  const { setSaved, setEditorOpen, setImportOpen } = actions;
  const showImport = protocol === "nfs" && admin;
  const editor = usersView
    ? { icon: <PersonAddAltIcon />, label: "sharing.enroll", testId: "sharing-enroll-button" }
    : { icon: <AddIcon />, label: "sharing.create", testId: "sharing-add-button" };
  const editorDisabled = !inventory || inventoryQuery.isError;
  return (
    <Stack direction="row" gap={1} flexWrap="wrap" alignItems="center">
      {admin && (
        <Button
          variant="contained"
          startIcon={editor.icon}
          disabled={editorDisabled}
          onClick={() => {
            setSaved(false);
            setEditorOpen(true);
          }}
          data-testid={editor.testId}
        >
          {getLabel(editor.label)}
        </Button>
      )}
      {showImport && (
        <Button
          startIcon={<UploadFileIcon />}
          onClick={() => setImportOpen(true)}
          data-testid="nfs-import-button"
        >
          {getLabel("sharing.nfsImportTitle")}
        </Button>
      )}
      <Button
        startIcon={<RefreshIcon />}
        onClick={() => void inventoryQuery.refetch()}
        disabled={inventoryQuery.isFetching}
        data-testid="sharing-refresh-button"
      >
        {getLabel("sharing.refresh")}
      </Button>
    </Stack>
  );
}

/** Maps container-visible share paths to their display paths on the host. */
function shareDisplayPath(path: string, hostRoot: string | undefined): string {
  if (!hostRoot || (path !== "/shares" && !path.startsWith("/shares/"))) return path;
  return hostRoot + path.slice("/shares".length);
}

/** Renders inventory entries or the enrolled CIFS users for the active view. */
function SharingResults({
  protocol,
  usersView,
  admin,
  inventory,
  actions,
}: PageView & { inventory: Inventory; actions: Actions }): ReactElement | null {
  if (usersView) {
    if (!("shares" in inventory)) return null;
    return (
      <SharingUsers
        users={inventory.users}
        shares={inventory.shares}
        onChangePassword={(user) => {
          actions.setPasswordSaved(false);
          actions.setPasswordUser(user);
        }}
      />
    );
  }
  const entries = "shares" in inventory ? inventory.shares : inventory.exports;
  return (
    <SharingInventory
      entries={entries.map((entry) => ({
        ...entry,
        path: shareDisplayPath(entry.path, inventory.host_root),
      }))}
      protocol={protocol}
      showPath={admin}
    />
  );
}

/** Shows the inventory request state and feedback from share operations. */
function SharingFeedback({
  query,
  usersView,
  actions,
}: Pick<PanelProps, "query" | "usersView" | "actions">): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <>
      {query.isError && <Alert severity="error">{getLabel("sharing.unavailable")}</Alert>}
      {actions.saved && <Alert severity="success">{getLabel("sharing.saved")}</Alert>}
      {actions.passwordSaved && (
        <Alert severity="success">{getLabel("common.passwordChanged")}</Alert>
      )}
      {query.isPending && (
        <CircularProgress
          aria-label={getLabel(usersView ? "sharing.loadingUsers" : "sharing.loading")}
        />
      )}
    </>
  );
}

/** Refreshes inventory after the administrator creates a share or enrollment. */
function ShareEditor({
  protocol,
  usersView,
  admin,
  query,
  actions,
}: PanelProps): ReactElement | null {
  const inventory = query.data;
  if (!admin || !actions.editorOpen || !inventory) return null;
  const enrolledUsers = "shares" in inventory ? inventory.users : [];
  return (
    <SharingEditorDialog
      mode={usersView ? "enroll" : "create"}
      protocol={protocol}
      roots={inventory.roots}
      hostRoot={inventory.host_root}
      sourceBrowser={inventory.source_browser === true}
      enrolledUsers={enrolledUsers}
      onClose={() => actions.setEditorOpen(false)}
      onSaved={() => {
        actions.setEditorOpen(false);
        actions.setSaved(true);
        void query.refetch();
      }}
    />
  );
}

/** Opens the applicable sharing dialogs. */
function SharingDialogs(props: PanelProps): ReactElement {
  const { importOpen, setImportOpen, passwordUser, setPasswordUser, setPasswordSaved } =
    props.actions;
  return (
    <>
      {importOpen && <NFSImportDialog onClose={() => setImportOpen(false)} />}
      {passwordUser && (
        <SharingPasswordDialog
          name={passwordUser}
          onClose={() => setPasswordUser(undefined)}
          onSaved={() => {
            setPasswordUser(undefined);
            setPasswordSaved(true);
          }}
        />
      )}
      <ShareEditor {...props} />
    </>
  );
}

/** Displays a protocol's shares or the enrollment inventory for CIFS. */
export const SharingManagerPage = ({
  protocol,
  view = "shares",
}: SharingPageProps): ReactElement => {
  const { getLabel } = useLanguage();
  const { requireAdmin } = useRbac();
  const admin = requireAdmin();
  const cifs = protocol === "cifs";
  const query = useInventory(protocol, admin);
  const actions = useSharingActions();
  const page = { protocol, usersView: cifs && view === "users", admin };
  if (!cifs && !admin) return <Alert severity="error">{getLabel("sharing.forbidden")}</Alert>;
  return (
    <Stack spacing={2} data-testid={`sharing-${protocol}-page`}>
      <SharingHeading cifs={cifs} usersView={page.usersView} admin={admin} />
      <Stack spacing={2}>
        <SharingToolbar {...page} query={query} actions={actions} />
        <SharingFeedback query={query} usersView={page.usersView} actions={actions} />
        {query.data && <SharingResults {...page} inventory={query.data} actions={actions} />}
      </Stack>
      <SharingDialogs {...page} query={query} actions={actions} />
    </Stack>
  );
};
