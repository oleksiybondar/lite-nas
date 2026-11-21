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
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <TextField
              select
              label={getLabel("zfs.property")}
              value={property}
              onChange={(event) => {
                setPropertyName(event.target.value);
                setValue("");
              }}
              required
            >
              {Object.keys(choices).map((option) => (
                <MenuItem key={option} value={option}>
                  {getLabel(`zfs.property_${option}`)}
                </MenuItem>
              ))}
            </TextField>
            <ValueField
              property={property}
              choices={choices[property] ?? []}
              value={value}
              setValue={setValue}
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={close}>{getLabel("zfs.cancel")}</Button>
          <Button type="submit" variant="contained">
            {getLabel("zfs.save")}
          </Button>
        </DialogActions>
      </Box>
    </Dialog>
  );
};
