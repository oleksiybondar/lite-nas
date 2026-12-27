import { StandardDialog } from "@lite-nas/dialogs";
import {
  FileSelectionDialog,
  FolderSelectionDialog,
  fileServicePath,
} from "@lite-nas/file-browser";
import { useLanguage } from "@lite-nas/language";
import AutoFixHighIcon from "@mui/icons-material/AutoFixHigh";
import ImageSearchIcon from "@mui/icons-material/ImageSearch";
import LanguageIcon from "@mui/icons-material/Language";
import UploadFileIcon from "@mui/icons-material/UploadFile";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import IconButton from "@mui/material/IconButton";
import InputAdornment from "@mui/material/InputAdornment";
import MenuItem from "@mui/material/MenuItem";
import Stack from "@mui/material/Stack";
import TextField from "@mui/material/TextField";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useEffect, useRef, useState } from "react";
import { momentsApiPath, request } from "./api";
import { useFriends } from "./FriendsContext";
import { type GalleryLayoutMode, galleryLayoutModeSchema } from "./GalleryLayout";
import type { GalleryItem } from "./gallery-model";
import {
  addUserTag,
  chooseGalleryThumbnailPath,
  createGallery,
  listUserTags,
  removeUserTag,
  saveGalleryThumbnail,
  shareGalleryByUsername,
  updateGallery,
} from "./moments-data";
import { streamProtocol } from "./StreamContext";
import { type GalleryRecord, shareUsernameSchema, userTagInputSchema } from "./schemas";
import { ThumbnailMaker } from "./ThumbnailMaker";

/** Creates or edits an owned gallery and its separately stored user tags. */
// biome-ignore lint/complexity/noExcessiveLinesPerFunction: one modal owns the shared create and edit fields.
// biome-ignore lint/complexity/noExcessiveCognitiveComplexity: form state and conditional album fields stay together.
export function GalleryEditorDialog({
  open,
  gallery,
  items = [],
  workingDir,
  onClose,
  onSaved,
  onCoverSaved,
}: {
  open: boolean;
  gallery?: GalleryRecord;
  items?: readonly GalleryItem[];
  workingDir: string;
  onClose: () => void;
  onSaved: (gallery: GalleryRecord) => void;
  onCoverSaved?: (gallery: GalleryRecord) => void;
}): ReactElement {
  const { getLabel } = useLanguage();
  const { loadAllFriends } = useFriends();
  const [kind, setKind] = useState<"ALBUM" | "COLLECTION">(gallery?.type ?? "ALBUM");
  const [name, setName] = useState(gallery?.originalName ?? gallery?.name ?? "");
  const [description, setDescription] = useState(
    gallery?.originalDescription ?? gallery?.description ?? "",
  );
  const [visibility, setVisibility] = useState<"PRIVATE" | "PUBLIC">(
    gallery?.visibility ?? "PUBLIC",
  );
  const [layout, setLayout] = useState<GalleryLayoutMode>(gallery?.wallRenderStrategy ?? "mosaic");
  const [directory, setDirectory] = useState(gallery?.uploadDirectory ?? workingDir);
  const sourceIsPickerRoot = kind === "ALBUM" && !gallery && directory === workingDir;
  const [tags, setTags] = useState("");
  const [username, setUsername] = useState("");
  const [sharing, setSharing] = useState<string[]>([]);
  const [friends, setFriends] = useState<
    { username: string; firstName: string; lastName: string; nickname: string }[]
  >([]);
  const [tagsReady, setTagsReady] = useState(!gallery);
  const [createdGallery, setCreatedGallery] = useState<GalleryRecord | null>(null);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [coverPickerOpen, setCoverPickerOpen] = useState(false);
  const [generatorOpen, setGeneratorOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const initializedFor = useRef<string | null>(null);
  let coverLabel = getLabel("moments.editor.coverFirst");
  if (gallery?.thumbnailImageUrl) coverLabel = getLabel("moments.editor.coverUploaded");
  if (gallery?.thumbnailPath)
    coverLabel = getLabel("moments.editor.coverFile").replace("{path}", gallery.thumbnailPath);
  let coverPreview: string | null = null;
  if (gallery?.thumbnailPath)
    coverPreview = streamProtocol.image(fileServicePath("/f", gallery.thumbnailPath));
  else if (gallery?.thumbnailImageUrl) coverPreview = momentsApiPath(gallery.thumbnailImageUrl);
  // biome-ignore lint/complexity/noExcessiveCognitiveComplexity: initializing create and edit drafts belongs to this modal lifecycle.
  useEffect(() => {
    if (!open) {
      initializedFor.current = null;
      return;
    }
    const key = gallery?.id ?? "create";
    if (initializedFor.current === key) return;
    initializedFor.current = key;
    setKind(gallery?.type ?? "ALBUM");
    setName(gallery?.originalName ?? gallery?.name ?? "");
    setDescription(gallery?.originalDescription ?? gallery?.description ?? "");
    setVisibility(gallery?.visibility ?? "PUBLIC");
    setLayout(gallery?.wallRenderStrategy ?? "mosaic");
    setDirectory(gallery?.uploadDirectory ?? workingDir);
    setTags("");
    setUsername("");
    setSharing([]);
    void loadAllFriends()
      .then(setFriends)
      .catch(() => setFriends([]));
    setTagsReady(!gallery);
    setCreatedGallery(null);
    setCoverPickerOpen(false);
    setGeneratorOpen(false);
    setError(null);
    if (gallery) {
      void listUserTags(gallery.id)
        .then((items) => {
          setTags(items.map((item) => item.value).join(", "));
          setTagsReady(true);
        })
        .catch(() => setError(getLabel("moments.editor.loadTagsFailed")));
    }
  }, [open, gallery, workingDir, getLabel, loadAllFriends]);

  /** Persists a selected NAS image without discarding other modal drafts. */
  const chooseCover = async (path: string): Promise<void> => {
    if (!gallery) return;
    setBusy(true);
    try {
      const saved = await chooseGalleryThumbnailPath(gallery.id, path);
      onCoverSaved?.(saved);
      setError(null);
    } catch {
      setError(getLabel("moments.editor.coverUseFailed"));
    } finally {
      setBusy(false);
    }
  };

  /** Uploads a browser image or a generated image as the gallery cover. */
  const uploadCover = async (image: Blob): Promise<void> => {
    if (!gallery) return;
    setBusy(true);
    try {
      const saved = await saveGalleryThumbnail(gallery.id, image);
      onCoverSaved?.(saved);
      setGeneratorOpen(false);
      setError(null);
    } catch {
      setError(getLabel("moments.editor.coverUploadFailed"));
      throw new Error(getLabel("moments.editor.coverUploadFailed"));
    } finally {
      setBusy(false);
    }
  };

  // biome-ignore lint/complexity/noExcessiveCognitiveComplexity: metadata and user tags are separate backend routes for one save action.
  // biome-ignore lint/complexity/noExcessiveLinesPerFunction: one submission coordinates the existing metadata, tag, and share routes.
  const submit = async (): Promise<void> => {
    setBusy(true);
    setError(null);
    let metadataSaved = false;
    try {
      const desired = [
        ...new Set(
          tags
            .split(",")
            .map((value) => value.trim())
            .filter(Boolean),
        ),
      ];
      for (const value of desired) userTagInputSchema.parse({ value });
      const usernames =
        visibility === "PRIVATE" ? [...new Set([...sharing, username.trim()].filter(Boolean))] : [];
      for (const login of usernames) shareUsernameSchema.parse({ username: login });
      const saved =
        gallery || createdGallery
          ? await updateGallery((gallery ?? createdGallery)?.id ?? "", {
              name,
              description,
              visibility,
              wallRenderStrategy: layout,
            })
          : await createGallery(
              kind === "ALBUM"
                ? {
                    type: kind,
                    name,
                    description,
                    visibility,
                    wallRenderStrategy: layout,
                    uploadDirectory: directory,
                  }
                : { type: kind, name, description, visibility, wallRenderStrategy: layout },
            );
      metadataSaved = true;
      if (!gallery) setCreatedGallery(saved);
      const currentTags = await listUserTags(saved.id);
      for (const tag of currentTags) {
        if (!desired.includes(tag.value)) await removeUserTag(saved.id, tag.id);
      }
      for (const value of desired) {
        if (!currentTags.some((tag) => tag.value === value)) await addUserTag(saved.id, value);
      }
      for (const login of usernames) await shareGalleryByUsername(saved.id, login);
      onSaved(saved);
    } catch {
      setError(
        metadataSaved
          ? getLabel("moments.editor.partialSaveFailed")
          : getLabel("moments.editor.saveFailed"),
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <StandardDialog
        open={open}
        onClose={() => !busy && onClose()}
        closeDisabled={busy}
        fullWidth
        maxWidth="lg"
        keepMounted
        title={
          gallery ? getLabel("moments.editor.editTitle") : getLabel("moments.editor.createTitle")
        }
        closeLabel={
          gallery ? getLabel("moments.editor.closeEditor") : getLabel("moments.editor.closeCreator")
        }
        actions={
          <>
            <Button disabled={busy} onClick={onClose}>
              {getLabel("moments.editor.cancel")}
            </Button>
            <Button
              disabled={busy || !tagsReady || !name.trim() || sourceIsPickerRoot}
              onClick={() => void submit()}
            >
              {gallery ? getLabel("moments.editor.save") : getLabel("moments.editor.create")}
            </Button>
          </>
        }
      >
        <Stack spacing={2} sx={{ pt: 1 }}>
          {!gallery && (
            <TextField
              select
              label={getLabel("moments.editor.type")}
              value={kind}
              onChange={(event) => setKind(event.target.value as "ALBUM" | "COLLECTION")}
            >
              <MenuItem value="ALBUM">{getLabel("moments.editor.album")}</MenuItem>
              <MenuItem value="COLLECTION">{getLabel("moments.editor.collection")}</MenuItem>
            </TextField>
          )}
          <TextField
            label={getLabel("moments.editor.name")}
            InputProps={
              gallery?.nameLanguage
                ? {
                    startAdornment: (
                      <InputAdornment position="start">
                        <LanguageIcon
                          titleAccess={getLabel(
                            `moments.translation.language.${gallery.nameLanguage}`,
                          )}
                        />
                      </InputAdornment>
                    ),
                  }
                : undefined
            }
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
          <TextField
            label={getLabel("moments.editor.description")}
            InputProps={
              gallery?.descriptionLanguage
                ? {
                    startAdornment: (
                      <InputAdornment position="start">
                        <LanguageIcon
                          titleAccess={getLabel(
                            `moments.translation.language.${gallery.descriptionLanguage}`,
                          )}
                        />
                      </InputAdornment>
                    ),
                  }
                : undefined
            }
            multiline
            minRows={3}
            value={description}
            onChange={(event) => setDescription(event.target.value)}
          />
          <TextField
            select
            label={getLabel("moments.editor.visibility")}
            value={visibility}
            onChange={(event) => setVisibility(event.target.value as "PRIVATE" | "PUBLIC")}
          >
            <MenuItem value="PRIVATE">{getLabel("moments.feed.private")}</MenuItem>
            <MenuItem value="PUBLIC">{getLabel("moments.feed.public")}</MenuItem>
          </TextField>
          <TextField
            select
            label={getLabel("moments.editor.layout")}
            value={layout}
            onChange={(event) => {
              const parsed = galleryLayoutModeSchema.safeParse(event.target.value);
              if (parsed.success) setLayout(parsed.data);
            }}
          >
            <MenuItem value="mosaic">{getLabel("moments.editor.layoutMosaic")}</MenuItem>
            <MenuItem value="justified">{getLabel("moments.editor.layoutJustified")}</MenuItem>
            <MenuItem value="masonry">{getLabel("moments.editor.layoutMasonry")}</MenuItem>
            <MenuItem value="grid">{getLabel("moments.editor.layoutGrid")}</MenuItem>
          </TextField>
          <TextField
            label={getLabel("moments.editor.tags")}
            value={tags}
            onChange={(event) => setTags(event.target.value)}
          />
          {visibility === "PRIVATE" && (
            <>
              <Stack direction="row" spacing={1}>
                <TextField
                  select
                  label={getLabel("moments.editor.shareWith")}
                  value={username}
                  onChange={(event) => setUsername(event.target.value)}
                  fullWidth
                >
                  {friends.map((friend) => (
                    <MenuItem key={friend.username} value={friend.username}>
                      {friend.nickname ||
                        [friend.firstName, friend.lastName].filter(Boolean).join(" ") ||
                        friend.username}
                    </MenuItem>
                  ))}
                </TextField>
                <Button
                  disabled={!username}
                  onClick={() => {
                    const login = username.trim();
                    setSharing((current) => [...new Set([...current, login])]);
                    setUsername("");
                  }}
                >
                  {getLabel("moments.editor.add")}
                </Button>
              </Stack>
              {sharing.length > 0 && (
                <Stack direction="row" spacing={1} flexWrap="wrap">
                  {sharing.map((login) => (
                    <Chip
                      key={login}
                      label={login}
                      onDelete={() =>
                        setSharing((current) => current.filter((item) => item !== login))
                      }
                    />
                  ))}
                </Stack>
              )}
            </>
          )}
          {kind === "ALBUM" && !gallery && (
            <>
              <Button onClick={() => setPickerOpen(true)}>
                {getLabel("moments.editor.sourceFolder").replace("{directory}", directory)}
              </Button>
              {sourceIsPickerRoot && (
                <Alert severity="info">{getLabel("moments.editor.chooseAlbumFolder")}</Alert>
              )}
            </>
          )}
          {gallery?.type === "ALBUM" && gallery.uploadDirectory && (
            <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: "anywhere" }}>
              {getLabel("moments.editor.sourceFolder").replace(
                "{directory}",
                gallery.uploadDirectory,
              )}
            </Typography>
          )}
          {gallery && (
            <Stack direction="row" spacing={1} alignItems="center">
              {coverPreview ? (
                <Tooltip title={coverLabel} arrow>
                  <Box
                    component="img"
                    src={coverPreview}
                    alt={coverLabel}
                    sx={{ width: 40, height: 40, borderRadius: 1, objectFit: "cover" }}
                  />
                </Tooltip>
              ) : (
                <Typography variant="body2" color="text.secondary">
                  {coverLabel}
                </Typography>
              )}
              <Tooltip title={getLabel("moments.editor.chooseCover")} arrow>
                <span>
                  <IconButton
                    aria-label={getLabel("moments.editor.chooseCover")}
                    onClick={() => setCoverPickerOpen(true)}
                    disabled={busy}
                  >
                    <ImageSearchIcon />
                  </IconButton>
                </span>
              </Tooltip>
              <Tooltip title={getLabel("moments.editor.uploadCover")} arrow>
                <span>
                  <IconButton
                    component="label"
                    aria-label={getLabel("moments.editor.uploadCover")}
                    disabled={busy}
                  >
                    <UploadFileIcon />
                    <input
                      hidden
                      type="file"
                      accept="image/png,image/jpeg"
                      onChange={(event) => {
                        const file = event.target.files?.[0];
                        if (file) void uploadCover(file).catch(() => undefined);
                        event.target.value = "";
                      }}
                    />
                  </IconButton>
                </span>
              </Tooltip>
              <Tooltip title={getLabel("moments.editor.generateCover")} arrow>
                <span>
                  <IconButton
                    aria-label={getLabel("moments.editor.generateCover")}
                    onClick={() => setGeneratorOpen(true)}
                    disabled={busy}
                  >
                    <AutoFixHighIcon />
                  </IconButton>
                </span>
              </Tooltip>
            </Stack>
          )}
          {error && <Alert severity="error">{error}</Alert>}
        </Stack>
      </StandardDialog>
      <FolderSelectionDialog
        open={pickerOpen}
        initialDirectory={directory}
        allowCreateDirectory
        onClose={() => setPickerOpen(false)}
        onSelect={setDirectory}
        request={request}
      />
      {gallery && (
        <>
          <FileSelectionDialog
            open={coverPickerOpen}
            initialDirectory={workingDir}
            extensionFilter={{
              include: ["jpg", "jpeg", "png", "gif", "webp", "avif", "heic", "heif"],
            }}
            onClose={() => setCoverPickerOpen(false)}
            onSelect={(path) => {
              setCoverPickerOpen(false);
              void chooseCover(path);
            }}
            request={request}
          />
          <StandardDialog
            open={generatorOpen}
            onClose={() => setGeneratorOpen(false)}
            fullWidth
            maxWidth="xl"
            title={getLabel("moments.editor.generateCover")}
            closeLabel={getLabel("moments.editor.closeGenerator")}
          >
            {generatorOpen && <ThumbnailMaker items={items} onSave={uploadCover} />}
          </StandardDialog>
        </>
      )}
    </>
  );
}
