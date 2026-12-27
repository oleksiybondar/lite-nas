import { useLanguage } from "@lite-nas/language";
import {
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  MenuItem,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import { type FormEvent, type ReactElement, useState } from "react";
import { setProperty } from "./api";
import { propertyOptions, type ZFSItem } from "./schemas";

/** Inputs and callbacks for the selected ZFS object's settings. */
type SettingsDialogProps = {
  item: ZFSItem | null;
  onClose: () => void;
  refresh: () => Promise<void>;
  setError: (error: string) => void;
};

/** Returns the help text for a free-form property value. */
const propertyHint = (property: string, getLabel: (key: string) => string): string => {
  if (property === "mountpoint") return getLabel("zfs.mountpointHint");
  if (property === "quota" || property === "volsize") return getLabel("zfs.sizeHint");
  return "";
};

/** Checks whether a setting can be submitted and confirms volume resizing. */
const canSaveSetting = (
  item: ZFSItem | null,
  property: string,
  resizeMessage: string,
): item is ZFSItem & { kind: "pool" | "dataset" | "volume" } => {
  if (!item || item.kind === "snapshot") return false;
  return property !== "volsize" || window.confirm(resizeMessage);
};

/** Renders a choice list or a free-form value for the selected property. */
const ValueField = ({
  property,
  choices,
  value,
  setValue,
}: {
  property: string;
  choices: string[];
  value: string;
  setValue: (value: string) => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  if (property && choices.length)
    return (
      <TextField
        select
        label={getLabel("zfs.value")}
        value={value}
        onChange={(event) => setValue(event.target.value)}
        required
      >
        {choices.map((option) => (
          <MenuItem key={option} value={option}>
            {option}
          </MenuItem>
        ))}
      </TextField>
    );
  return (
    <TextField
      label={getLabel("zfs.value")}
      helperText={propertyHint(property, getLabel)}
      value={value}
      onChange={(event) => setValue(event.target.value)}
      required
    />
  );
};

/** Renders the input section for the property selected for editing. */
const PropertyEditor = ({
  property,
  choices,
  value,
  setValue,
}: {
  property: string;
  choices: string[];
  value: string;
  setValue: (value: string) => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack
      component="section"
      aria-label={`${getLabel("zfs.changeSetting")}: ${property}`}
      spacing={1}
      sx={{ p: 1.5, border: 1, borderColor: "divider", borderRadius: 1 }}
    >
      <Typography variant="subtitle2">
        {getLabel("zfs.property")}: {property}
      </Typography>
      <ValueField property={property} choices={choices} value={value} setValue={setValue} />
    </Stack>
  );
};

/** Shows the object's current properties and offers edit actions for supported settings. */
const PropertyList = ({
  item,
  choices,
  onEdit,
}: {
  item: ZFSItem | null;
  choices: Record<string, string[]>;
  onEdit: (name: string) => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const properties = Object.entries(item?.properties ?? {}).sort(([left], [right]) =>
    left.localeCompare(right),
  );
  return properties.length === 0 ? (
    <Typography color="text.secondary">{getLabel("zfs.noProperties")}</Typography>
  ) : (
    <Stack divider={<Divider flexItem />}>
      {properties.map(([name, currentValue]) => {
        const editable = Object.hasOwn(choices, name);
        return (
          <Stack
            key={name}
            data-testid="zfs-property-row"
            data-property={name}
            direction="row"
            alignItems="flex-start"
            justifyContent="space-between"
            spacing={2}
            sx={{ py: 1, minWidth: 0 }}
          >
            <Box sx={{ minWidth: 0 }}>
              <Typography variant="body2" sx={{ fontWeight: 600, overflowWrap: "anywhere" }}>
                {name}
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: "anywhere" }}>
                {currentValue}
              </Typography>
            </Box>
            {editable && (
              <Button
                size="small"
                aria-label={`${getLabel("zfs.editProperty")} ${name}`}
                data-testid="zfs-property-edit-button"
                onClick={() => onEdit(name)}
              >
                {getLabel("zfs.editProperty")}
              </Button>
            )}
          </Stack>
        );
      })}
    </Stack>
  );
};

/** Displays editable properties and submits one confirmed setting change. */
export const ZFSSettingsDialog = ({
  item,
  onClose,
  refresh,
  setError,
}: SettingsDialogProps): ReactElement => {
  const { getLabel } = useLanguage();
  const [property, setPropertyName] = useState("");
  const [value, setValue] = useState("");
  const choices = item && item.kind !== "snapshot" ? propertyOptions[item.kind] : {};
  const editProperty = (name: string) => {
    setPropertyName(name);
    setValue("");
  };
  const close = () => {
    setPropertyName("");
    setValue("");
    onClose();
  };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!canSaveSetting(item, property, getLabel("zfs.confirmResize"))) return;
    try {
      await setProperty(item.kind, item.name, property, value);
      close();
      await refresh();
    } catch {
      setError(getLabel("zfs.actionFailed"));
    }
  };
  return (
    <Dialog open={item !== null} onClose={close} fullWidth>
      <Box component="form" onSubmit={(event) => void submit(event)} data-testid="zfs-setting-form">
        <DialogTitle>
          {getLabel("zfs.settings")}: {item?.name}
        </DialogTitle>
        <DialogContent sx={{ maxHeight: "70vh" }}>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <Typography variant="subtitle2">{getLabel("zfs.currentSettings")}</Typography>
            {property && (
              <PropertyEditor
                property={property}
                choices={choices[property] ?? []}
                value={value}
                setValue={setValue}
              />
            )}
            <PropertyList item={item} choices={choices} onEdit={editProperty} />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={close}>{getLabel("zfs.cancel")}</Button>
          <Button type="submit" variant="contained" disabled={!property || !value}>
            {getLabel("zfs.save")}
          </Button>
        </DialogActions>
      </Box>
    </Dialog>
  );
};
