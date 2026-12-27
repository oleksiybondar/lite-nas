import { useLanguage } from "@lite-nas/language";
import AddIcon from "@mui/icons-material/Add";
import {
  Alert,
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
import { useDockerManager } from "./DockerManagerContext";
import { type DockerCreatePayload, dockerCreatePayloadSchema } from "./schemas";

/** Holds editable input before parsing it into Docker settings. */
type FormValues = {
  image: string;
  name: string;
  command: string;
  environment: string;
  ports: string;
  mounts: string;
  restartPolicy: DockerCreatePayload["restart_policy"];
  interactive: boolean;
};

/** Splits newline-separated settings while preserving each command argument. */
const lines = (value: string): string[] =>
  value
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);

/** Parses one host-to-container port mapping per line. */
const parsePorts = (value: string): DockerCreatePayload["ports"] =>
  lines(value).map((line) => {
    const match = /^(\d{1,5}):(\d{1,5})(?:\/(tcp|udp))?$/.exec(line);
    if (!match) throw new Error("invalid port mapping");
    return {
      host: Number(match[1]),
      container: Number(match[2]),
      protocol: (match[3] ?? "tcp") as "tcp" | "udp",
    };
  });

/** Parses one host path or named volume mapping per line. */
const parseMounts = (value: string): DockerCreatePayload["mounts"] =>
  lines(value).map((line) => {
    const match = /^([^:]+):(\/[^:]+)(:ro)?$/.exec(line);
    if (!match) throw new Error("invalid mount");
    return { source: match[1], target: match[2], read_only: Boolean(match[3]) };
  });

/** Converts form text to the validated payload sent through the API layer. */
const parseForm = (values: FormValues): DockerCreatePayload =>
  dockerCreatePayloadSchema.parse({
    image: values.image.trim(),
    name: values.name.trim(),
    command: lines(values.command),
    environment: lines(values.environment),
    ports: parsePorts(values.ports),
    mounts: parseMounts(values.mounts),
    restart_policy: values.restartPolicy,
    interactive: values.interactive,
  });

/** Updates one field while preserving the rest of the form. */
type Update = <K extends keyof FormValues>(key: K, value: FormValues[K]) => void;

/** Renders image, name, command, and environment inputs. */
const DockerIdentityFields = ({
  values,
  update,
}: {
  values: FormValues;
  update: Update;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <>
      <TextField
        required
        label={getLabel("docker.imageReference")}
        value={values.image}
        onChange={(event) => update("image", event.target.value)}
        placeholder="example/image:latest"
      />
      <TextField
        label={getLabel("docker.containerName")}
        value={values.name}
        onChange={(event) => update("name", event.target.value)}
      />
      <TextField
        multiline
        minRows={2}
        label={getLabel("docker.commandArgs")}
        helperText={getLabel("docker.commandHint")}
        value={values.command}
        onChange={(event) => update("command", event.target.value)}
      />
      <TextField
        multiline
        minRows={2}
        label={getLabel("docker.environment")}
        helperText={getLabel("docker.environmentHint")}
        value={values.environment}
        onChange={(event) => update("environment", event.target.value)}
      />
    </>
  );
};

/** Renders published port and mount inputs. */
const DockerResourceFields = ({
  values,
  update,
}: {
  values: FormValues;
  update: Update;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <>
      <TextField
        multiline
        minRows={2}
        label={getLabel("docker.ports")}
        helperText={getLabel("docker.portsHint")}
        value={values.ports}
        onChange={(event) => update("ports", event.target.value)}
      />
      <TextField
        multiline
        minRows={2}
        label={getLabel("docker.mounts")}
        helperText={getLabel("docker.mountsHint")}
        value={values.mounts}
        onChange={(event) => update("mounts", event.target.value)}
      />
    </>
  );
};

/** Renders restart policy and stdin/TTY settings. */
const DockerRunFields = ({
  values,
  update,
}: {
  values: FormValues;
  update: Update;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <>
      <TextField
        select
        label={getLabel("docker.restartPolicy")}
        value={values.restartPolicy}
        onChange={(event) =>
          update("restartPolicy", event.target.value as FormValues["restartPolicy"])
        }
      >
        {(["no", "always", "unless-stopped", "on-failure"] as const).map((policy) => (
          <MenuItem key={policy} value={policy}>
            {getLabel(`docker.restart.${policy}`)}
          </MenuItem>
        ))}
      </TextField>
      <FormControlLabel
        control={
          <Checkbox
            checked={values.interactive}
            onChange={(event) => update("interactive", event.target.checked)}
          />
        }
        label={getLabel("docker.interactive")}
      />
    </>
  );
};

/** Collects a container's image and run settings without shell interpretation. */
export const DockerCreateDialog = (): ReactElement => {
  const { getLabel } = useLanguage();
  const { busy, create } = useDockerManager();
  const [open, setOpen] = useState(false);
  const [invalid, setInvalid] = useState(false);
  const [requestFailed, setRequestFailed] = useState(false);
  const [values, setValues] = useState<FormValues>({
    image: "",
    name: "",
    command: "",
    environment: "",
    ports: "",
    mounts: "",
    restartPolicy: "no",
    interactive: false,
  });
  const update: Update = (key, value) => setValues((current) => ({ ...current, [key]: value }));
  const submit = async (event: FormEvent): Promise<void> => {
    event.preventDefault();
    setInvalid(false);
    setRequestFailed(false);
    try {
      if (await create(parseForm(values))) setOpen(false);
      else setRequestFailed(true);
    } catch {
      setInvalid(true);
    }
  };
  return (
    <>
      <Button startIcon={<AddIcon />} disabled={busy} onClick={() => setOpen(true)}>
        {getLabel("docker.create")}
      </Button>
      <Dialog
        open={open}
        onClose={() => {
          if (!busy) setOpen(false);
        }}
        fullWidth
        maxWidth="sm"
      >
        <DialogTitle>{getLabel("docker.create")}</DialogTitle>
        <Box component="form" onSubmit={(event) => void submit(event)}>
          <DialogContent>
            <Stack spacing={2} sx={{ pt: 1 }}>
              {invalid && <Alert severity="error">{getLabel("docker.invalidCreate")}</Alert>}
              {requestFailed && <Alert severity="error">{getLabel("docker.actionFailed")}</Alert>}
              <DockerIdentityFields values={values} update={update} />
              <DockerResourceFields values={values} update={update} />
              <DockerRunFields values={values} update={update} />
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button onClick={() => setOpen(false)} disabled={busy}>
              {getLabel("docker.cancel")}
            </Button>
            <Button type="submit" variant="contained" disabled={busy}>
              {getLabel("docker.createAndStart")}
            </Button>
          </DialogActions>
        </Box>
      </Dialog>
    </>
  );
};
