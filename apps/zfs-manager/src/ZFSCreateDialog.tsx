import { useLanguage } from "@lite-nas/language";
import {
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  MenuItem,
  Stack,
  TextField,
} from "@mui/material";
import { type FormEvent, type ReactElement, useState } from "react";
import { createItem } from "./api";
import { type CreatePayload, createSchema, type ZFSItem, type ZFSView } from "./schemas";

/** Inputs and callbacks for creating an object in the selected ZFS view. */
type CreateDialogProps = {
  open: boolean;
  onClose: () => void;
  kind: ZFSItem["kind"];
  view: ZFSView;
  refresh: () => Promise<void>;
  setError: (error: string) => void;
};

/** Collects optional pool, volume, or snapshot fields for creation. */
const KindFields = ({
  kind,
  layout,
  setLayout,
  devices,
  setDevices,
  size,
  setSize,
  recursive,
  setRecursive,
}: {
  kind: ZFSItem["kind"];
  layout: "single" | "mirror" | "raidz";
  setLayout: (value: "single" | "mirror" | "raidz") => void;
  devices: string;
  setDevices: (value: string) => void;
  size: string;
  setSize: (value: string) => void;
  recursive: boolean;
  setRecursive: (value: boolean) => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <>
      {kind === "pool" && (
        <>
          <TextField
            select
            label={getLabel("zfs.layout")}
            value={layout}
            onChange={(event) => setLayout(event.target.value as typeof layout)}
          >
            {["single", "mirror", "raidz"].map((option) => (
              <MenuItem key={option} value={option}>
                {getLabel(`zfs.${option}`)}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            multiline
            minRows={3}
            label={getLabel("zfs.devices")}
            helperText={getLabel("zfs.devicesHint")}
            value={devices}
            onChange={(event) => setDevices(event.target.value)}
            required
          />
        </>
      )}
      {kind === "volume" && (
        <TextField
          label={getLabel("zfs.size")}
          helperText={getLabel("zfs.sizeHint")}
          value={size}
          onChange={(event) => setSize(event.target.value)}
          required
        />
      )}
      {kind === "snapshot" && (
        <TextField
          select
          label={getLabel("zfs.recursive")}
          value={String(recursive)}
          onChange={(event) => setRecursive(event.target.value === "true")}
        >
          <MenuItem value="false">{getLabel("zfs.no")}</MenuItem>
          <MenuItem value="true">{getLabel("zfs.yes")}</MenuItem>
        </TextField>
      )}
    </>
  );
};

/** Builds the existing creation payload from validated form fields. */
const createPayload = ({
  kind,
  name,
  layout,
  devices,
  size,
  recursive,
}: {
  kind: ZFSItem["kind"];
  name: string;
  layout: "single" | "mirror" | "raidz";
  devices: string;
  size: string;
  recursive: boolean;
}): CreatePayload => ({
  kind,
  name,
  ...(kind === "pool"
    ? {
        layout,
        devices: devices
          .split(/\r?\n/)
          .map((part) => part.trim())
          .filter(Boolean),
      }
    : {}),
  ...(kind === "volume" ? { size } : {}),
  ...(kind === "snapshot" ? { recursive } : {}),
});

/** Confirms a pool creation because it changes the selected devices. */
const confirmCreate = (kind: ZFSItem["kind"], message: string): boolean =>
  kind !== "pool" || window.confirm(message);

/** Reports an invalid creation request before invoking the API. */
const validCreate = (
  payload: CreatePayload,
  setError: (error: string) => void,
  message: string,
): boolean => {
  if (createSchema.safeParse(payload).success) return true;
  setError(message);
  return false;
};

/** Shows the create form's cancel and submit actions. */
const CreateActions = ({ onClose }: { onClose: () => void }): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <DialogActions>
      <Button onClick={onClose}>{getLabel("zfs.cancel")}</Button>
      <Button type="submit" variant="contained">
        {getLabel("zfs.create")}
      </Button>
    </DialogActions>
  );
};

/** Collects the name shared by every ZFS creation form. */
const NameField = ({
  name,
  setName,
}: {
  name: string;
  setName: (name: string) => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <TextField
      label={getLabel("zfs.name")}
      value={name}
      onChange={(event) => setName(event.target.value)}
      required
      inputProps={{ "data-testid": "zfs-name-input" }}
    />
  );
};

/** Displays the create form and submits a validated ZFS object request. */
export const ZFSCreateDialog = ({
  open,
  onClose,
  kind,
  view,
  refresh,
  setError,
}: CreateDialogProps): ReactElement => {
  const { getLabel } = useLanguage();
  const [name, setName] = useState("");
  const [layout, setLayout] = useState<"single" | "mirror" | "raidz">("single");
  const [devices, setDevices] = useState("");
  const [size, setSize] = useState("");
  const [recursive, setRecursive] = useState(false);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const payload = createPayload({ kind, name, layout, devices, size, recursive });
    if (
      !validCreate(payload, setError, getLabel("zfs.invalidInput")) ||
      !confirmCreate(kind, getLabel("zfs.confirmCreatePool"))
    )
      return;
    try {
      await createItem(payload);
      onClose();
      setName("");
      setDevices("");
      setSize("");
      await refresh();
    } catch {
      setError(getLabel("zfs.actionFailed"));
    }
  };
  return (
    <Dialog open={open} onClose={onClose} fullWidth>
      <Box component="form" onSubmit={(event) => void submit(event)} data-testid="zfs-create-form">
        <DialogTitle>
          {getLabel("zfs.create")} {getLabel(`zfs.${view}`)}
        </DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <NameField name={name} setName={setName} />
            <KindFields
              kind={kind}
              layout={layout}
              setLayout={setLayout}
              devices={devices}
              setDevices={setDevices}
              size={size}
              setSize={setSize}
              recursive={recursive}
              setRecursive={setRecursive}
            />
          </Stack>
        </DialogContent>
        <CreateActions onClose={onClose} />
      </Box>
    </Dialog>
  );
};
