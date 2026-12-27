import { useLanguage } from "@lite-nas/language";
import AddRoundedIcon from "@mui/icons-material/AddRounded";
import DeleteOutlineRoundedIcon from "@mui/icons-material/DeleteOutlineRounded";
import {
  Alert,
  Autocomplete,
  Box,
  Button,
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Stack,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from "@mui/material";
import type { SelectChangeEvent } from "@mui/material/Select";
import type {
  SystemServiceInventoryItem,
  WatchdogTarget,
} from "@schemas/management/service-watchdog";
import type { ReactElement } from "react";

type DesiredStateChoice = "" | "running" | "stopped";
type RecoveryChoice = "" | "enabled" | "disabled";

interface AddTargetFormProps {
  availableServices: SystemServiceInventoryItem[];
  selectedService: SystemServiceInventoryItem | null;
  selectedState: DesiredStateChoice;
  selectedRecovery: RecoveryChoice;
  onServiceChange: (service: SystemServiceInventoryItem | null) => void;
  onStateChange: (state: DesiredStateChoice) => void;
  onRecoveryChange: (recovery: RecoveryChoice) => void;
  onAdd: () => void;
}

/**
 * Renders the service picker, required policy choices, and add action.
 */
export const AddTargetForm = ({
  availableServices,
  selectedService,
  selectedState,
  selectedRecovery,
  onServiceChange,
  onStateChange,
  onRecoveryChange,
  onAdd,
}: AddTargetFormProps): ReactElement => {
  const { getLabel } = useLanguage();
  const canAdd = Boolean(selectedService && selectedState && selectedRecovery);
  return (
    <Paper variant="outlined" sx={{ p: 2 }}>
      <Stack spacing={2}>
        <Typography variant="h6" component="h2">
          {getLabel("admin.watchdog.addTitle")}
        </Typography>
        <Box
          sx={{
            display: "grid",
            gap: 2,
            gridTemplateColumns: { xs: "1fr", md: "2fr 1fr 1fr auto" },
          }}
        >
          <Autocomplete
            options={availableServices}
            value={selectedService}
            getOptionLabel={(service) =>
              service.description ? `${service.name} — ${service.description}` : service.name
            }
            isOptionEqualToValue={(option, value) => option.name === value.name}
            onChange={(_event, value) => onServiceChange(value)}
            renderInput={(params) => (
              <TextField
                {...params}
                label={getLabel("admin.watchdog.service")}
                data-testid="watchdog-service-picker"
              />
            )}
            noOptionsText={getLabel("admin.watchdog.noAvailableServices")}
          />
          <DesiredStatePicker value={selectedState} onChange={onStateChange} />
          <RecoveryPicker value={selectedRecovery} onChange={onRecoveryChange} />
          <Button
            variant="contained"
            startIcon={<AddRoundedIcon />}
            onClick={onAdd}
            disabled={!canAdd}
            data-testid="watchdog-add-service"
          >
            {getLabel("admin.watchdog.add")}
          </Button>
        </Box>
      </Stack>
    </Paper>
  );
};

interface DesiredStatePickerProps {
  value: DesiredStateChoice;
  onChange: (state: DesiredStateChoice) => void;
}

/**
 * Renders the desired runtime state choice for a new target.
 */
const DesiredStatePicker = ({ value, onChange }: DesiredStatePickerProps): ReactElement => {
  const { getLabel } = useLanguage();
  const handleChange = (event: SelectChangeEvent): void => {
    const state = event.target.value;
    onChange(state === "running" || state === "stopped" ? state : "");
  };
  return (
    <FormControl fullWidth>
      <InputLabel id="watchdog-add-state-label">
        {getLabel("admin.watchdog.desiredState")}
      </InputLabel>
      <Select
        labelId="watchdog-add-state-label"
        label={getLabel("admin.watchdog.desiredState")}
        value={value}
        onChange={handleChange}
        data-testid="watchdog-add-state"
      >
        <MenuItem value="">
          <em>{getLabel("admin.watchdog.chooseState")}</em>
        </MenuItem>
        <MenuItem value="running">{getLabel("admin.watchdog.running")}</MenuItem>
        <MenuItem value="stopped">{getLabel("admin.watchdog.stopped")}</MenuItem>
      </Select>
    </FormControl>
  );
};

interface RecoveryPickerProps {
  value: RecoveryChoice;
  onChange: (recovery: RecoveryChoice) => void;
}

/**
 * Renders the explicit recovery-policy choice required when adding a target.
 */
const RecoveryPicker = ({ value, onChange }: RecoveryPickerProps): ReactElement => {
  const { getLabel } = useLanguage();
  const handleChange = (event: SelectChangeEvent): void => {
    const recovery = event.target.value;
    onChange(recovery === "enabled" || recovery === "disabled" ? recovery : "");
  };
  return (
    <FormControl fullWidth>
      <InputLabel id="watchdog-add-recovery-label">
        {getLabel("admin.watchdog.recovery")}
      </InputLabel>
      <Select
        labelId="watchdog-add-recovery-label"
        label={getLabel("admin.watchdog.recovery")}
        value={value}
        onChange={handleChange}
        data-testid="watchdog-add-recovery"
      >
        <MenuItem value="">
          <em>{getLabel("admin.watchdog.chooseRecovery")}</em>
        </MenuItem>
        <MenuItem value="enabled">{getLabel("admin.watchdog.recoveryEnabled")}</MenuItem>
        <MenuItem value="disabled">{getLabel("admin.watchdog.recoveryDisabled")}</MenuItem>
      </Select>
    </FormControl>
  );
};

interface TargetTableProps {
  targets: WatchdogTarget[];
  inventory: SystemServiceInventoryItem[];
  onUpdate: (unit: string, update: Partial<WatchdogTarget>) => void;
  onRemove: (unit: string) => void;
}

/**
 * Shows the monitored targets and their editable policy controls.
 */
export const TargetListPanel = ({
  targets,
  inventory,
  onUpdate,
  onRemove,
}: TargetTableProps): ReactElement => {
  const { getLabel } = useLanguage();
  if (targets.length === 0) {
    return (
      <Paper variant="outlined">
        <Alert severity="info" sx={{ m: 2 }}>
          {getLabel("admin.watchdog.noTargets")}
        </Alert>
      </Paper>
    );
  }
  return (
    <Paper variant="outlined">
      <TableContainer sx={{ overflowX: "auto" }}>
        <Table aria-label={getLabel("admin.watchdog.title")}>
          <TargetTableHead />
          <TableBody>
            {targets.map((target) => (
              <TargetTableRow
                key={target.unit}
                target={target}
                description={
                  inventory.find((service) => service.name === target.unit)?.description ?? ""
                }
                onUpdate={onUpdate}
                onRemove={onRemove}
              />
            ))}
          </TableBody>
        </Table>
      </TableContainer>
    </Paper>
  );
};

/**
 * Renders localized labels for the monitored-target columns.
 */
const TargetTableHead = (): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <TableHead>
      <TableRow>
        <TableCell>{getLabel("admin.watchdog.service")}</TableCell>
        <TableCell>{getLabel("admin.watchdog.description")}</TableCell>
        <TableCell>{getLabel("admin.watchdog.desiredState")}</TableCell>
        <TableCell>{getLabel("admin.watchdog.recovery")}</TableCell>
        <TableCell align="right">{getLabel("admin.watchdog.actions")}</TableCell>
      </TableRow>
    </TableHead>
  );
};

interface TargetTableRowProps {
  target: WatchdogTarget;
  description: string;
  onUpdate: (unit: string, update: Partial<WatchdogTarget>) => void;
  onRemove: (unit: string) => void;
}

/**
 * Renders one service row with runtime-state, recovery, and removal controls.
 */
const TargetTableRow = ({
  target,
  description,
  onUpdate,
  onRemove,
}: TargetTableRowProps): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <TableRow data-test-class="watchdog-target-row" data-test-name={target.unit}>
      <TableCell>{target.unit}</TableCell>
      <TableCell>{description}</TableCell>
      <TableCell>
        <TargetStatePicker target={target} onUpdate={onUpdate} />
      </TableCell>
      <TableCell>
        <Switch
          checked={target.recover}
          onChange={(_event, checked) => onUpdate(target.unit, { recover: checked })}
          inputProps={{ "aria-label": getLabel("admin.watchdog.recovery") }}
          data-test-class="watchdog-recovery-toggle"
          data-test-name={target.unit}
        />
      </TableCell>
      <TableCell align="right">
        <IconButton
          aria-label={getLabel("admin.watchdog.remove")}
          onClick={() => onRemove(target.unit)}
          data-test-class="watchdog-remove-target"
          data-test-name={target.unit}
        >
          <DeleteOutlineRoundedIcon />
        </IconButton>
      </TableCell>
    </TableRow>
  );
};

interface TargetStatePickerProps {
  target: WatchdogTarget;
  onUpdate: (unit: string, update: Partial<WatchdogTarget>) => void;
}

/**
 * Renders a monitored service's desired runtime state selector.
 */
const TargetStatePicker = ({ target, onUpdate }: TargetStatePickerProps): ReactElement => {
  const { getLabel } = useLanguage();
  const handleChange = (event: SelectChangeEvent): void => {
    const state = event.target.value;
    if (state === "running" || state === "stopped") {
      onUpdate(target.unit, { desired_state: state });
    }
  };
  return (
    <FormControl size="small" fullWidth>
      <InputLabel id={`watchdog-state-${target.unit}`}>
        {getLabel("admin.watchdog.desiredState")}
      </InputLabel>
      <Select
        labelId={`watchdog-state-${target.unit}`}
        label={getLabel("admin.watchdog.desiredState")}
        value={target.desired_state}
        onChange={handleChange}
        data-test-class="watchdog-target-state"
        data-test-name={target.unit}
        data-testid={`watchdog-target-state-${target.unit}`}
      >
        <MenuItem value="running">{getLabel("admin.watchdog.running")}</MenuItem>
        <MenuItem value="stopped">{getLabel("admin.watchdog.stopped")}</MenuItem>
      </Select>
    </FormControl>
  );
};

interface MonitoringContentProps extends TargetTableProps {
  error: string;
  saved: boolean;
  loading: boolean;
  saving: boolean;
  hasChanges: boolean;
  onApply: () => void;
  addForm: ReactElement;
}

/**
 * Composes page status messages, target controls, and the apply action.
 */
export const MonitoringContent = ({
  error,
  saved,
  loading,
  saving,
  hasChanges,
  onApply,
  addForm,
  targets,
  inventory,
  onUpdate,
  onRemove,
}: MonitoringContentProps): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <>
      <MonitoringStatus error={error} saved={saved} loading={loading} />
      {loading ? null : (
        <>
          {addForm}
          <TargetListPanel
            targets={targets}
            inventory={inventory}
            onUpdate={onUpdate}
            onRemove={onRemove}
          />
          <Stack direction="row" justifyContent="flex-end">
            <Button
              variant="contained"
              onClick={onApply}
              disabled={!hasChanges || saving}
              data-testid="watchdog-apply"
            >
              {saving ? getLabel("admin.watchdog.applying") : getLabel("admin.watchdog.apply")}
            </Button>
          </Stack>
        </>
      )}
    </>
  );
};

interface MonitoringStatusProps {
  error: string;
  saved: boolean;
  loading: boolean;
}

/**
 * Displays loading, error, and save confirmation messages for the page.
 */
const MonitoringStatus = ({ error, saved, loading }: MonitoringStatusProps): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <>
      {error && <Alert severity="error">{error}</Alert>}
      {saved && <Alert severity="success">{getLabel("admin.watchdog.saved")}</Alert>}
      {loading && <Alert severity="info">{getLabel("admin.watchdog.loading")}</Alert>}
    </>
  );
};
