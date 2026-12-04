import { useApi } from "@hooks/useApi";
import { FolderSelectionDialog } from "@lite-nas/file-browser";
import { useLanguage } from "@lite-nas/language";
import FolderOpenIcon from "@mui/icons-material/FolderOpen";
import {
  Alert,
  Autocomplete,
  Button,
  Checkbox,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import {
  nfsExportSchema,
  shareDirectorySchema,
  smbEnrollmentSchema,
  smbShareCreateSchema,
} from "@schemas/sharing";
import { type FormEvent, type ReactElement, useId, useState } from "react";
import { z } from "zod";

const validationError = z.object({
  title: z.string().optional(),
  errors: z.array(z.object({ location: z.string() })),
});

type DirectoryError = "invalidPathFormat" | "outsideShareRoot";

type Message =
  | "invalid"
  | "failed"
  | "invalidShareDirectory"
  | "protectedDirectory"
  | DirectoryError
  | "invalidNfsName";

/** Resolves a directory typed relative to the configured share root. */
function resolvePath(value: string, hostRoot: string | undefined, sourceBrowser: boolean): string {
  const directory = (sourceBrowser && value.startsWith("/") ? value : value.trim()).replace(
    /\/$/,
    "",
  );
  return hostRoot && directory && !directory.startsWith("/")
    ? `${hostRoot}/${directory}`
    : directory;
}

/** Validates the normalized path against the applicable host directory boundary. */
function resolveDirectory(value: string, hostRoot: string | undefined, sourceBrowser: boolean) {
  const path = resolvePath(value, hostRoot, sourceBrowser);
  if (!shareDirectorySchema.safeParse(path).success)
    return { path, error: "invalidPathFormat" as const };
  if (!sourceBrowser && hostRoot && path !== hostRoot && !path.startsWith(`${hostRoot}/`)) {
    return { path, error: "outsideShareRoot" as const };
  }
  return { path };
}

type Props = {
  protocol: "cifs" | "nfs";
  mode: "create" | "enroll";
  roots: string[];
  hostRoot: string | undefined;
  sourceBrowser: boolean;
  enrolledUsers: string[];
  onClose: () => void;
  onSaved: () => void;
};

type ShareForm = Pick<Props, "protocol" | "mode" | "hostRoot" | "sourceBrowser"> & {
  directory: string;
  guest: boolean;
  users: string[];
};

/** Converts the NFS export name to its public path. */
function nfsPseudo(value: FormDataEntryValue | null): string | undefined {
  const name = String(value ?? "")
    .trim()
    .replace(/^\//, "");
  const pseudo = `/${name}`;
  if (!/^\/[A-Za-z0-9._-]+(?:\/[A-Za-z0-9._-]+)*$/.test(pseudo)) return;
  if (name.split("/").some((part) => part === "." || part === "..")) return;
  return pseudo;
}

/** Reads the comma-separated NFS client filter. */
function nfsClients(values: FormData): string[] {
  const members = String(values.get("members") ?? "").trim();
  return members ? members.split(",").map((value) => value.trim()) : [];
}

/** Validates the selected operation and returns the request to submit. */
function shareRequest(values: FormData, form: ShareForm) {
  const name = values.get("name");
  if (form.mode === "enroll") {
    return {
      suffix: "users",
      parsed: smbEnrollmentSchema.safeParse({
        name,
        password: values.get("password"),
      }),
    } as const;
  }
  const pseudo = form.protocol === "nfs" ? nfsPseudo(name) : undefined;
  if (form.protocol === "nfs" && !pseudo) return { error: "invalidNfsName" as const };
  const { path, error } = resolveDirectory(form.directory, form.hostRoot, form.sourceBrowser);
  if (error) return { error };
  return shareRequestForProtocol(values, form, path, pseudo);
}

/** Builds the protocol-specific payload from the validated directory. */
function shareRequestForProtocol(
  values: FormData,
  form: ShareForm,
  path: string,
  pseudo: string | undefined,
) {
  const read_only = values.has("read_only");
  if (form.protocol === "cifs") {
    return {
      suffix: "shares",
      parsed: smbShareCreateSchema.safeParse({
        name: values.get("name"),
        path,
        read_only,
        guest: form.guest,
        users: form.guest ? [] : form.users,
      }),
    } as const;
  }
  return {
    suffix: "exports",
    parsed: nfsExportSchema.safeParse({
      pseudo,
      path,
      read_only,
      clients: nfsClients(values),
    }),
  } as const;
}

/** Maps gateway path failures to the editor's directory messages. */
async function shareFailure(response: Response, enroll: boolean): Promise<Message> {
  if (enroll || response.status !== 422) return "failed";
  const problem = validationError.safeParse(await response.json());
  if (!problem.success || !problem.data.errors.some(({ location }) => location === "body.path"))
    return "failed";
  return problem.data.title === "Protected share directory"
    ? "protectedDirectory"
    : "invalidShareDirectory";
}

/** Sends the validated share request and returns any user-facing failure. */
async function sendShareRequest(
  post: ReturnType<typeof useApi>["post"],
  form: ShareForm,
  suffix: string,
  data: Parameters<ReturnType<typeof useApi>["post"]>[1],
): Promise<Message | undefined> {
  const response = await post(`/api/sharing/${form.protocol}/${suffix}`, data).execute();
  if (!response.ok) return shareFailure(response, form.mode === "enroll");
}

/** Submits the validated operation and keeps the editor's feedback in sync. */
function useShareSubmit(onSaved: () => void) {
  const { post } = useApi();
  const [message, setMessage] = useState<Message>();
  const [saving, setSaving] = useState(false);
  const submit = async (values: FormData, form: ShareForm): Promise<void> => {
    const request = shareRequest(values, form);
    if ("error" in request) return setMessage(request.error);
    const { suffix, parsed } = request;
    if (!parsed.success) return setMessage("invalid");
    setMessage(undefined);
    setSaving(true);
    await sendShareRequest(post, form, suffix, parsed.data)
      .then((failure) => {
        if (failure) setMessage(failure);
        else onSaved();
      })
      .catch(() => setMessage("failed"))
      .finally(() => setSaving(false));
  };
  return { message, setMessage, saving, submit };
}

const directoryErrors: ReadonlySet<Message> = new Set([
  "invalidShareDirectory",
  "protectedDirectory",
  "outsideShareRoot",
  "invalidPathFormat",
]);

/** Selects the path guidance for the active directory browser. */
function directoryHint(sourceBrowser: boolean, hostRoot: string | undefined) {
  if (sourceBrowser) return "sharing.anyHostDirectoryHint";
  return hostRoot ? "sharing.hostDirectoryHint" : "sharing.mountDirectoryHint";
}

/** Displays and validates the directory field and its browse action. */
function ShareDirectoryField({
  directory,
  hostRoot,
  sourceBrowser,
  roots,
  saving,
  message,
  setDirectory,
  setMessage,
  setPickerOpen,
}: {
  directory: string;
  hostRoot: string | undefined;
  sourceBrowser: boolean;
  roots: string[];
  saving: boolean;
  message: Message | undefined;
  setDirectory: (directory: string) => void;
  setMessage: (message?: Message) => void;
  setPickerOpen: (open: boolean) => void;
}): ReactElement {
  const { getLabel } = useLanguage();
  const directoryHasError = message !== undefined && directoryErrors.has(message);
  return (
    <Stack direction={{ xs: "column", sm: "row" }} spacing={1} alignItems={{ sm: "flex-start" }}>
      <TextField
        name="path"
        required
        fullWidth
        label={getLabel("sharing.path")}
        value={directory}
        onChange={(event) => {
          setDirectory(event.target.value);
          if (directoryHasError) setMessage(undefined);
        }}
        onBlur={() => {
          const { error } = resolveDirectory(directory, hostRoot, sourceBrowser);
          if (error) setMessage(error);
        }}
        error={directoryHasError}
        helperText={getLabel(directoryHint(sourceBrowser, hostRoot)).replace(
          "{root}",
          hostRoot ?? roots.join(", "),
        )}
        data-testid="sharing-directory-field"
      />
      {(sourceBrowser || hostRoot) && (
        <Button
          type="button"
          variant="outlined"
          startIcon={<FolderOpenIcon />}
          disabled={saving}
          onClick={() => setPickerOpen(true)}
          sx={{ whiteSpace: "nowrap", minHeight: 56 }}
          data-testid="sharing-browse-folder"
        >
          {getLabel("sharing.browseFolders")}
        </Button>
      )}
    </Stack>
  );
}

/** Collects the guest or enrolled-user access policy for a CIFS share. */
function SmbAccessFields({
  guest,
  setGuest,
  enrolledUsers,
  selectedUsers,
  setSelectedUsers,
}: {
  guest: boolean;
  setGuest: (guest: boolean) => void;
  enrolledUsers: string[];
  selectedUsers: string[];
  setSelectedUsers: (users: string[]) => void;
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Stack spacing={1}>
      <FormControlLabel
        control={<Checkbox checked={guest} onChange={(event) => setGuest(event.target.checked)} />}
        label={getLabel("sharing.publicGuest")}
        data-testid="sharing-public-guest"
      />
      {guest ? (
        <Typography variant="caption" color="text.secondary">
          {getLabel("sharing.publicGuestHint")}
        </Typography>
      ) : (
        <Autocomplete
          multiple
          options={enrolledUsers}
          value={selectedUsers}
          onChange={(_, users) => setSelectedUsers(users)}
          noOptionsText={getLabel("sharing.noMatchingUsers")}
          data-testid="sharing-smb-user-picker"
          renderInput={(params) => (
            <TextField
              {...params}
              label={getLabel("sharing.shareUsers")}
              helperText={
                enrolledUsers.length === 0 ? getLabel("sharing.enrollBeforeSharing") : undefined
              }
            />
          )}
        />
      )}
    </Stack>
  );
}

/** Owns the mutable inputs for creating shares and enrolling SMB users. */
function useShareEditor(props: Props) {
  const { hostRoot, roots, sourceBrowser, onSaved, protocol, mode } = props;
  const { message, setMessage, saving, submit } = useShareSubmit(onSaved);
  const [directory, setDirectory] = useState(
    hostRoot ?? (roots.length === 1 ? roots[0] : "") ?? "",
  );
  const [pickerOpen, setPickerOpen] = useState(false);
  const [guest, setGuest] = useState(false);
  const [selectedUsers, setSelectedUsers] = useState<string[]>([]);

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void submit(new FormData(event.currentTarget), {
      protocol,
      mode,
      hostRoot,
      sourceBrowser,
      directory,
      guest,
      users: selectedUsers,
    });
  };
  const selectDirectory = (path: string) => {
    setDirectory(path);
    setMessage(resolveDirectory(path, hostRoot, sourceBrowser).error);
  };
  return {
    message,
    setMessage,
    saving,
    directory,
    setDirectory,
    pickerOpen,
    setPickerOpen,
    guest,
    setGuest,
    selectedUsers,
    setSelectedUsers,
    handleSubmit,
    selectDirectory,
  };
}

type Editor = ReturnType<typeof useShareEditor>;

/** Describes the error with the directory root used by the current editor. */
function shareErrorText(
  message: Message,
  props: Props,
  getLabel: ReturnType<typeof useLanguage>["getLabel"],
): string {
  const key =
    props.sourceBrowser && message === "invalidShareDirectory"
      ? "sharing.hostDirectoryUnavailable"
      : `sharing.${message}`;
  return getLabel(key).replace("{root}", props.hostRoot ?? props.roots.join(", "));
}

/** Shows the fields required for enrollment or share creation. */
function SharingEditorFields({ props, editor }: { props: Props; editor: Editor }): ReactElement {
  const { getLabel } = useLanguage();
  const { mode, protocol } = props;
  const { message } = editor;
  const enroll = mode === "enroll";
  const cifs = protocol === "cifs";
  return (
    <Stack spacing={2} sx={{ pt: 1 }}>
      {message && <Alert severity="error">{shareErrorText(message, props, getLabel)}</Alert>}
      <TextField
        name="name"
        required
        autoFocus
        label={getLabel(enroll ? "sharing.unixUser" : "sharing.name")}
        error={message === "invalidNfsName"}
        helperText={!cifs ? getLabel("sharing.nfsNameHint") : undefined}
        data-testid="sharing-name-field"
      />
      {enroll ? (
        <TextField
          name="password"
          type="password"
          autoComplete="new-password"
          required
          label={getLabel("sharing.password")}
        />
      ) : (
        <CreateShareFields props={props} editor={editor} />
      )}
    </Stack>
  );
}

/** Shows the directory and protocol-specific access settings. */
function CreateShareFields({ props, editor }: { props: Props; editor: Editor }): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <>
      <ShareDirectoryField {...editor} {...props} />
      {props.protocol === "cifs" ? (
        <SmbAccessFields {...editor} enrolledUsers={props.enrolledUsers} />
      ) : (
        <TextField
          name="members"
          label={getLabel("sharing.clients")}
          helperText={getLabel("sharing.clientsHint")}
        />
      )}
      <FormControlLabel
        control={<Checkbox name="read_only" />}
        label={getLabel("sharing.readOnly")}
      />
    </>
  );
}

/** Configures the browser for unrestricted or root-scoped folder selection. */
function directoryBrowser(sourceBrowser: boolean, hostRoot: string | undefined) {
  if (sourceBrowser) return { initialDirectory: "/" };
  if (hostRoot) return { initialDirectory: hostRoot, rootDirectory: hostRoot };
}

/** Opens the browser within the roots available to the share editor. */
function ShareDirectoryPicker({
  props,
  editor,
}: {
  props: Props;
  editor: Editor;
}): ReactElement | null {
  const { sourceBrowser, hostRoot } = props;
  if (!editor.pickerOpen) return null;
  const browser = directoryBrowser(sourceBrowser, hostRoot);
  if (!browser) return null;
  return (
    <FolderSelectionDialog
      open
      {...browser}
      onClose={() => editor.setPickerOpen(false)}
      onSelect={editor.selectDirectory}
    />
  );
}

/** Validates and submits one share or enrollment from a modal. */
export const SharingEditorDialog = (props: Props): ReactElement => {
  const { getLabel } = useLanguage();
  const titleId = useId();
  const editor = useShareEditor(props);
  const enroll = props.mode === "enroll";
  const title = getLabel(enroll ? "sharing.enroll" : "sharing.create");
  const needsUsers =
    !enroll && props.protocol === "cifs" && !editor.guest && editor.selectedUsers.length === 0;
  return (
    <>
      <Dialog
        open
        onClose={editor.saving ? undefined : props.onClose}
        aria-labelledby={titleId}
        maxWidth="sm"
        fullWidth
      >
        <form
          onSubmit={editor.handleSubmit}
          data-testid={enroll ? "sharing-enroll-form" : "sharing-create-form"}
        >
          <DialogTitle id={titleId}>{title}</DialogTitle>
          <DialogContent>
            <SharingEditorFields props={props} editor={editor} />
          </DialogContent>
          <DialogActions>
            <Button disabled={editor.saving} onClick={props.onClose}>
              {getLabel("common.cancel")}
            </Button>
            <Button
              type="submit"
              variant="contained"
              disabled={editor.saving || needsUsers}
              data-testid="sharing-submit-button"
            >
              {title}
            </Button>
          </DialogActions>
        </form>
      </Dialog>
      <ShareDirectoryPicker props={props} editor={editor} />
    </>
  );
};
