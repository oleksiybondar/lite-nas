import { useLanguage } from "@lite-nas/language";
import {
  Autocomplete,
  Box,
  Button,
  Checkbox,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  MenuItem,
  Stack,
  TextField,
} from "@mui/material";
import { type FormEvent, type ReactElement, useState } from "react";
import { createItem } from "./api";
import {
  type CreatePayload,
  createSchema,
  validSnapshotSource,
  type ZFSItem,
  type ZFSView,
} from "./schemas";

/** Inputs and callbacks for creating an object in the selected ZFS view. */
type CreateDialogProps = {
  open: boolean;
  items: ZFSItem[];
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
        <FormControlLabel
          control={
            <Checkbox checked={recursive} onChange={(_, checked) => setRecursive(checked)} />
          }
          label={getLabel("zfs.recursive")}
        />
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

/** Lists available parent paths or snapshot sources from the loaded inventory. */
const getSourcePaths = (kind: ZFSItem["kind"], items: ZFSItem[]): string[] => {
  const sources = items.filter((item) => {
    const isParent = item.kind === "pool" || item.kind === "dataset";
    if (kind === "dataset") return isParent;
    return (isParent || item.kind === "volume") && validSnapshotSource(item.name);
  });
  return [...new Set(sources.map((item) => item.name))].sort();
};

/** Selects an inventory path as a dataset parent or snapshot source. */
const SourceField = ({
  kind,
  paths,
  value,
  onChange,
}: {
  kind: ZFSItem["kind"];
  paths: string[];
  value: string | null;
  onChange: (value: string | null) => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Autocomplete
      options={paths}
      value={value}
      onChange={(_, selected) => onChange(selected)}
      openOnFocus
      openText={getLabel("zfs.openPaths")}
      closeText={getLabel("zfs.closePaths")}
      clearText={getLabel("zfs.clearPath")}
      noOptionsText={getLabel("zfs.noMatchingPaths")}
      renderInput={(params) => (
        <TextField
          {...params}
          label={getLabel(kind === "dataset" ? "zfs.parentPath" : "zfs.snapshotSource")}
          required
        />
      )}
    />
  );
};

const nameLabels = {
  dataset: "zfs.datasetName",
  snapshot: "zfs.snapshotName",
  pool: "zfs.name",
  volume: "zfs.name",
} as const;

/** Collects the object name and shows form validation feedback. */
const NameField = ({
  kind,
  value,
  onChange,
  invalid,
}: {
  kind: ZFSItem["kind"];
  value: string;
  onChange: (value: string) => void;
  invalid: boolean;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <TextField
      label={getLabel(nameLabels[kind])}
      value={value}
      onChange={(event) => onChange(event.target.value)}
      error={invalid}
      helperText={invalid ? getLabel("zfs.invalidInput") : undefined}
      required
      inputProps={{ "data-testid": "zfs-name-input" }}
    />
  );
};

/** Shows the create form's cancel and submit actions. */
const CreateActions = ({
  onClose,
  disabled,
}: {
  onClose: () => void;
  disabled: boolean;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <DialogActions>
      <Button onClick={onClose}>{getLabel("zfs.cancel")}</Button>
      <Button type="submit" variant="contained" disabled={disabled}>
        {getLabel("zfs.create")}
      </Button>
    </DialogActions>
  );
};

/** Builds a full object name when a valid parent or snapshot source is selected. */
const getCreateName = (
  kind: ZFSItem["kind"],
  name: string,
  source: string | null,
): string | null => {
  if (kind === "pool" || kind === "volume") return name;
  if (source === null || name.includes("/")) return null;
  const separator = kind === "snapshot" ? "@" : "/";
  return `${source}${separator}${name}`;
};

/** Creates the object, resets the form after success, and reloads the inventory. */
const submitCreate = async (
  payload: CreatePayload,
  { onClose, refresh, setError }: CreateDialogProps,
  reset: () => void,
  errorMessage: string,
): Promise<void> => {
  try {
    await createItem(payload);
    onClose();
    reset();
    await refresh();
  } catch {
    setError(errorMessage);
  }
};

/** Stores the pool, volume, and snapshot fields and clears submitted values. */
const useKindFields = (kind: ZFSItem["kind"]) => {
  const [layout, setLayout] = useState<"single" | "mirror" | "raidz">("single");
  const [devices, setDevices] = useState("");
  const [size, setSize] = useState("");
  const [recursive, setRecursive] = useState(false);
  const reset = () => {
    setRecursive(false);
    setDevices("");
    setSize("");
  };
  return {
    fields: {
      kind,
      layout,
      setLayout,
      devices,
      setDevices,
      size,
      setSize,
      recursive,
      setRecursive,
    },
    reset,
  };
};

/** Manages form input and validates the creation payload before submission. */
const useCreateForm = (props: CreateDialogProps) => {
  const { kind, items } = props;
  const { getLabel } = useLanguage();
  const [name, setName] = useState("");
  const [source, setSource] = useState<string | null>(null);
  const [invalid, setInvalid] = useState(false);
  const { fields, reset: resetKindFields } = useKindFields(kind);
  const needsSource = kind === "dataset" || kind === "snapshot";
  const paths = needsSource ? getSourcePaths(kind, items) : [];
  const selectedSource = paths.find((path) => path === source) ?? null;
  const changeName = (value: string) => {
    setName(value);
    setInvalid(false);
  };
  const reset = () => {
    setName("");
    setSource(null);
    resetKindFields();
  };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const fullName = getCreateName(kind, name, selectedSource);
    const payload = createPayload({ ...fields, name: fullName ?? "" });
    const isValid = fullName !== null && createSchema.safeParse(payload).success;
    setInvalid(!isValid);
    if (!isValid || !confirmCreate(kind, getLabel("zfs.confirmCreatePool"))) return;
    await submitCreate(payload, props, reset, getLabel("zfs.actionFailed"));
  };
  return {
    name,
    changeName,
    invalid,
    needsSource,
    paths,
    selectedSource,
    setSource,
    fields,
    submit,
  };
};

/** Displays the create form and submits a validated ZFS object request. */
export const ZFSCreateDialog = (props: CreateDialogProps): ReactElement => {
  const { open, onClose, kind, view } = props;
  const { getLabel } = useLanguage();
  const form = useCreateForm(props);
  return (
    <Dialog open={open} onClose={onClose} fullWidth>
      <Box
        component="form"
        onSubmit={(event) => void form.submit(event)}
        data-testid="zfs-create-form"
      >
        <DialogTitle>
          {getLabel("zfs.create")} {getLabel(`zfs.${view}`)}
        </DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {form.needsSource && (
              <SourceField
                kind={kind}
                paths={form.paths}
                value={form.selectedSource}
                onChange={form.setSource}
              />
            )}
            <NameField
              kind={kind}
              value={form.name}
              onChange={form.changeName}
              invalid={form.invalid}
            />
            <KindFields {...form.fields} />
          </Stack>
        </DialogContent>
        <CreateActions
          onClose={onClose}
          disabled={form.needsSource && form.selectedSource === null}
        />
      </Box>
    </Dialog>
  );
};
