import { useLanguage } from "@lite-nas/language";
import CloseIcon from "@mui/icons-material/Close";
import VisibilityIcon from "@mui/icons-material/Visibility";
import VisibilityOffIcon from "@mui/icons-material/VisibilityOff";
import {
  Alert,
  Box,
  Button,
  Dialog,
  DialogContent,
  DialogTitle,
  IconButton,
  Paper,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from "@mui/material";
import type { ReactElement } from "react";
import { useId, useState } from "react";
import { ExplorerPanel } from "./ExplorerPanel";
import { FileExplorerProvider, useFileExplorer } from "./FileExplorerContext";
import type { FileExtensionFilter, FileServiceRequest } from "./file-service";
import { createDirectory, filterFileEntries, visibleFileEntries } from "./file-service";
import { hostPathSchema, newFolderNameSchema } from "./schemas";

/** Configuration for one reusable File Service folder or file picker. */
export interface FileSelectionPageProps {
  kind: "directory" | "file";
  initialDirectory: string;
  rootDirectory?: string;
  extensionFilter?: FileExtensionFilter;
  showHeading?: boolean;
  allowCreateDirectory?: boolean;
  onSelect: (path: string) => void;
  request?: FileServiceRequest;
}

/** Props shared by the modal folder and file selectors. */
export interface FileSelectionDialogProps extends FileSelectionPageProps {
  open: boolean;
  onClose: () => void;
}

/** Opens a bounded modal browser with its own scrolling directory list. */
function SelectionDialog({
  open,
  onClose,
  onSelect,
  ...pickerProps
}: FileSelectionDialogProps): ReactElement {
  const { getLabel } = useLanguage();
  const title = getLabel(
    pickerProps.kind === "directory" ? "fileBrowser.selectFolder" : "fileBrowser.selectFile",
  );
  const titleId = useId();
  const closeLabel = getLabel(
    pickerProps.kind === "directory"
      ? "fileBrowser.closeFolderSelector"
      : "fileBrowser.closeFileSelector",
  );
  return (
    <Dialog
      open={open}
      onClose={onClose}
      aria-labelledby={titleId}
      fullWidth
      maxWidth="lg"
      PaperProps={{
        sx: { height: "min(82vh, 800px)", display: "flex", overflow: "hidden" },
      }}
    >
      <DialogTitle id={titleId} sx={{ display: "flex", alignItems: "center", gap: 1 }}>
        <Box sx={{ flex: 1 }}>{title}</Box>
        <IconButton aria-label={closeLabel} onClick={onClose} edge="end" size="small">
          <CloseIcon />
        </IconButton>
      </DialogTitle>
      <DialogContent sx={{ display: "flex", flex: 1, minHeight: 0, overflow: "hidden" }}>
        <FileSelectionPage
          {...pickerProps}
          showHeading={false}
          onSelect={(path) => {
            onSelect(path);
            onClose();
          }}
        />
      </DialogContent>
    </Dialog>
  );
}

/** Reusable modal for selecting one folder from File Service. */
export function FolderSelectionDialog(
  props: Omit<FileSelectionDialogProps, "kind" | "extensionFilter">,
): ReactElement {
  return <SelectionDialog {...props} kind="directory" />;
}

/** Reusable modal for selecting one file with optional extension rules. */
export function FileSelectionDialog(props: Omit<FileSelectionDialogProps, "kind">): ReactElement {
  return <SelectionDialog {...props} kind="file" />;
}

/** Owns a browsing context that starts at a validated path within the optional root. */
export function FileSelectionPage(props: FileSelectionPageProps): ReactElement {
  const initialDirectory = hostPathSchema.parse(props.initialDirectory);
  const root = props.rootDirectory === undefined ? "/" : hostPathSchema.parse(props.rootDirectory);
  const withinRoot =
    root === "/" || initialDirectory === root || initialDirectory.startsWith(`${root}/`);
  return (
    <FileExplorerProvider initialDirectory={withinRoot ? initialDirectory : root}>
      <FileSelectionControls {...props} />
    </FileExplorerProvider>
  );
}

/** Validates one child folder name against both name and complete host-path limits. */
function newDirectoryPath(directory: string, name: string): string | null {
  const parsed = newFolderNameSchema.safeParse(name);
  if (!parsed.success) return null;
  const source = hostPathSchema.safeParse(`${directory === "/" ? "" : directory}/${parsed.data}`);
  return source.success ? source.data : null;
}

/** Creates a validated child of the currently browsed directory and opens it for selection. */
function FolderCreateControls({
  directory,
  onCreated,
}: {
  directory: string;
  onCreated: (path: string) => void;
}): ReactElement {
  const { getLabel } = useLanguage();
  const [creating, setCreating] = useState(false);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const validName = newFolderNameSchema.safeParse(name).success;

  /** Sends one validated path to File Service before opening the new directory. */
  const submit = async (): Promise<void> => {
    const path = newDirectoryPath(directory, name);
    if (path === null) {
      setError(getLabel("explorer.folderNameInvalid"));
      return;
    }
    setBusy(true);
    setError("");
    try {
      await createDirectory(path);
      onCreated(path);
      setName("");
      setCreating(false);
    } catch {
      setError(getLabel("explorer.folderCreateFailed"));
    } finally {
      setBusy(false);
    }
  };

  return creating ? (
    <Stack spacing={1} sx={{ flex: "0 0 auto" }}>
      <Typography variant="body2">
        {getLabel("explorer.createIn")} {directory}
      </Typography>
      <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1 }}>
        <TextField
          autoFocus
          size="small"
          label={getLabel("explorer.folderName")}
          sx={{ flex: "1 1 180px" }}
          value={name}
          disabled={busy}
          onChange={(event) => {
            setName(event.target.value);
            setError("");
          }}
          onKeyDown={(event) => {
            if (event.key === "Enter") void submit();
          }}
        />
        <Button disabled={busy || !validName} onClick={() => void submit()}>
          {getLabel("explorer.create")}
        </Button>
        <Button disabled={busy} onClick={() => setCreating(false)}>
          {getLabel("common.cancel")}
        </Button>
      </Stack>
      {error && <Alert severity="error">{error}</Alert>}
    </Stack>
  ) : (
    <Button sx={{ alignSelf: "flex-start" }} onClick={() => setCreating(true)}>
      {getLabel("common.newFolder")}
    </Button>
  );
}

/** Shows a single directory panel and confirms one matching path. */
// biome-ignore lint/complexity/noExcessiveCognitiveComplexity: the two picker modes share one small control flow.
// biome-ignore lint/complexity/noExcessiveLinesPerFunction: picker layout stays together for this shared component.
function FileSelectionControls({
  kind,
  extensionFilter,
  showHeading = true,
  allowCreateDirectory = false,
  rootDirectory,
  onSelect,
  request,
}: FileSelectionPageProps): ReactElement {
  const { getLabel } = useLanguage();
  const explorer = useFileExplorer();
  const [showHidden, setShowHidden] = useState(false);
  const panel = explorer.panels[0];
  const selected = filterFileEntries(
    visibleFileEntries(panel.selected, showHidden),
    extensionFilter,
  )[0];
  const selectedPath = selected?.kind === kind ? selected.path : null;
  const chosenPath = kind === "directory" ? (selectedPath ?? panel.directory) : selectedPath;
  const label = getLabel(
    kind === "directory" ? "fileBrowser.selectFolder" : "fileBrowser.selectFile",
  );
  const hiddenFilesLabel = getLabel(
    showHidden ? "fileBrowser.hideHidden" : "fileBrowser.showHidden",
  );

  return (
    <Stack
      spacing={2}
      sx={{
        flex: 1,
        height: "100%",
        width: "100%",
        minWidth: 0,
        minHeight: 0,
        overflow: "hidden",
      }}
      data-testid={kind === "directory" ? "file-selection-folder" : "file-selection-file"}
    >
      {showHeading && <Typography variant="h5">{label}</Typography>}
      <Box
        sx={{
          display: "flex",
          flex: 1,
          width: "100%",
          minWidth: 0,
          minHeight: 0,
          overflow: "hidden",
        }}
      >
        <ExplorerPanel
          panel={0}
          refresh={0}
          showHidden={showHidden}
          {...(extensionFilter ? { extensionFilter } : {})}
          selectableKind={kind}
          singleSelection
          showFiles={kind === "file"}
          {...(rootDirectory ? { rootDirectory } : {})}
          onOpenFile={(entry) => explorer.select(0, entry, false)}
          {...(request ? { request } : {})}
        />
      </Box>
      {kind === "directory" && allowCreateDirectory && (
        <FolderCreateControls
          directory={panel.directory}
          onCreated={(path) => explorer.navigate(0, path)}
        />
      )}
      <Paper variant="outlined" sx={{ flex: "0 0 auto", p: 1 }}>
        <Stack direction="row" alignItems="center" gap={1}>
          <Tooltip title={hiddenFilesLabel}>
            <IconButton
              aria-label={hiddenFilesLabel}
              aria-pressed={showHidden}
              onClick={() => setShowHidden((visible) => !visible)}
              color={showHidden ? "primary" : "default"}
            >
              {showHidden ? <VisibilityIcon /> : <VisibilityOffIcon />}
            </IconButton>
          </Tooltip>
          <Typography
            noWrap
            title={chosenPath ?? getLabel("fileBrowser.chooseFile")}
            sx={{ flex: 1, minWidth: 0 }}
          >
            {chosenPath ?? getLabel("fileBrowser.chooseFile")}
          </Typography>
          <Button
            variant="contained"
            disabled={chosenPath === null}
            onClick={() => {
              if (chosenPath !== null) onSelect(hostPathSchema.parse(chosenPath));
            }}
          >
            {label}
          </Button>
        </Stack>
      </Paper>
    </Stack>
  );
}
