import { useLanguage } from "@lite-nas/language";
import {
  Alert,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  MenuItem,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import type { FormEvent } from "react";
import type { InventoryEntry, Operation, View } from "./api";

interface DialogProps {
  view: View;
  busy: boolean;
  failed: boolean;
  cancel: () => void;
  apply: (operation: Operation) => Promise<void>;
}

/** Collects a new static route or inbound firewall rule and keeps failures in the modal. */
export function AddDialog({ view, busy, failed, cancel, apply }: DialogProps) {
  const { getLabel } = useLanguage();
  const title = getLabel(`networkManagement.${view}Add`);
  const help = getLabel(
    view === "routes" ? "networkManagement.routeAddHelp" : "networkManagement.firewallHelp",
  );
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void apply({ kind: "add", fields: formFields(new FormData(event.currentTarget)) });
  };
  return (
    <Dialog
      open
      fullWidth
      maxWidth="sm"
      onClose={busy ? undefined : cancel}
      aria-labelledby="network-add-title"
    >
      <form onSubmit={submit}>
        <DialogTitle id="network-add-title">{title}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <Typography color="text.secondary">{help}</Typography>
            {view === "routes" ? <RouteFields /> : <FirewallFields />}
            {failed && <Alert severity="error">{getLabel("networkManagement.failed")}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={cancel} disabled={busy}>
            {getLabel("networkManagement.cancel")}
          </Button>
          <Button type="submit" variant="contained" disabled={busy}>
            {getLabel("networkManagement.add")}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}

/** Confirms deletion using the exact operands supplied for the selected host entry. */
export function DeleteDialog({
  view,
  entry,
  busy,
  failed,
  cancel,
  apply,
}: DialogProps & { entry: InventoryEntry }) {
  const { getLabel } = useLanguage();
  const title = getLabel(`networkManagement.${view}Delete`);
  const fields = view === "routes" ? entry.route : entry.rule;
  const remove = () => {
    if (fields) void apply({ kind: "delete", fields });
  };
  return (
    <Dialog
      open
      fullWidth
      maxWidth="xs"
      onClose={busy ? undefined : cancel}
      aria-labelledby="network-delete-title"
    >
      <DialogTitle id="network-delete-title">{title}</DialogTitle>
      <DialogContent>
        <Stack spacing={2}>
          <Typography sx={{ overflowWrap: "anywhere" }}>{entry.label}</Typography>
          {entry.detail && <Typography color="text.secondary">{entry.detail}</Typography>}
          {failed && <Alert severity="error">{getLabel("networkManagement.failed")}</Alert>}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={cancel} disabled={busy} autoFocus>
          {getLabel("networkManagement.cancel")}
        </Button>
        <Button onClick={remove} disabled={busy || !fields} color="error" variant="contained">
          {getLabel("networkManagement.delete")}
        </Button>
      </DialogActions>
    </Dialog>
  );
}

/** Converts native form values into the contract's string and number fields. */
function formFields(form: FormData) {
  const fields: Record<string, string | number> = {};
  form.forEach((value, key) => {
    const field = fieldValue(key, value);
    if (field !== undefined) fields[key] = field;
  });
  return fields;
}

const numericFields = new Set(["port", "metric"]);

/** Preserves route metrics and firewall ports as numbers in the request. */
function fieldValue(key: string, value: FormDataEntryValue) {
  const trimmed = typeof value === "string" ? value.trim() : "";
  if (!trimmed) return undefined;
  return numericFields.has(key) ? Number(trimmed) : trimmed;
}

/** Captures the selectors for one static route. */
function RouteFields() {
  const { getLabel } = useLanguage();
  return (
    <>
      <TextField name="destination" label={getLabel("networkManagement.destination")} required />
      <TextField name="gateway" label={getLabel("networkManagement.gateway")} />
      <TextField name="device" label={getLabel("networkManagement.device")} />
      <TextField
        name="metric"
        label={getLabel("networkManagement.metric")}
        type="number"
        slotProps={{ htmlInput: { min: 0, max: 4294967295, step: 1 } }}
      />
    </>
  );
}

/** Captures the selectors for one inbound firewall rule. */
function FirewallFields() {
  const { getLabel } = useLanguage();
  return (
    <>
      <TextField
        select
        name="action"
        label={getLabel("networkManagement.policy")}
        defaultValue="allow"
      >
        <MenuItem value="allow">{getLabel("networkManagement.allow")}</MenuItem>
        <MenuItem value="deny">{getLabel("networkManagement.deny")}</MenuItem>
        <MenuItem value="reject">{getLabel("networkManagement.reject")}</MenuItem>
      </TextField>
      <TextField name="source" label={getLabel("networkManagement.source")} />
      <TextField
        name="port"
        label={getLabel("networkManagement.port")}
        type="number"
        required
        slotProps={{ htmlInput: { min: 1, max: 65535, step: 1 } }}
      />
      <TextField
        select
        name="protocol"
        label={getLabel("networkManagement.protocol")}
        defaultValue="tcp"
      >
        <MenuItem value="tcp">TCP</MenuItem>
        <MenuItem value="udp">UDP</MenuItem>
      </TextField>
    </>
  );
}
