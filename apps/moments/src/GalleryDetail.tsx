import {
  createDirectory,
  FileSelectionDialog,
  FolderSelectionDialog,
  fileServicePath,
  listDirectory,
} from "@lite-nas/file-browser";
import { UploadDialog } from "@lite-nas/file-upload";
import { useLanguage } from "@lite-nas/language";
import EditIcon from "@mui/icons-material/Edit";
import Alert from "@mui/material/Alert";
import Button from "@mui/material/Button";
import Stack from "@mui/material/Stack";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useEffect, useState } from "react";
import { request } from "./api";
import { Gallery } from "./Gallery";
import { GalleryEditorDialog } from "./GalleryEditorDialog";
import { galleryItemsFromPaths, galleryUploaderFromPath } from "./gallery-model";
import {
  addCollectionDirectory,
  changeCollectionFile,
  createGallery,
  galleryFiles,
  getGallery,
  listGalleries,
  listReferences,
  scanUploadedMedia,
} from "./moments-data";
import { defaultImageUiCooldownMs, type GalleryRecord, galleryLocationNames } from "./schemas";

/** Creates the member folder or confirms that an earlier upload already created it. */
async function ensureUploadDirectory(path: string): Promise<void> {
  try {
    await createDirectory(path);
  } catch {
    await listDirectory(path, new AbortController().signal);
  }
}

/** Loads authorized originals for an album or explicit collection membership. */
// biome-ignore lint/complexity/noExcessiveLinesPerFunction: gallery source loading and collection actions form one detail screen.
// biome-ignore lint/complexity/noExcessiveCognitiveComplexity: the owner edit control belongs beside the detail heading.
export function GalleryDetail({
  selected,
  userId,
  maxConcurrent,
  imageUiCooldownMs = defaultImageUiCooldownMs,
  workingDir,
  onBack,
}: {
  selected: GalleryRecord;
  userId: string;
  maxConcurrent: number;
  imageUiCooldownMs?: number;
  workingDir: string;
  onBack: () => void;
}): ReactElement {
  const { getLabel, language } = useLanguage();
  const [gallery, setGallery] = useState(selected);
  const [paths, setPaths] = useState<string[]>([]);
  const [memberPaths, setMemberPaths] = useState<string[]>([]);
  const [collections, setCollections] = useState<GalleryRecord[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [uploadError, setUploadError] = useState<string | null>(null);
  const [busy, setBusy] = useState(true);
  const [editing, setEditing] = useState(false);
  const [picker, setPicker] = useState<"file" | "directory" | null>(null);
  const [uploadOpen, setUploadOpen] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    setBusy(true);
    setError(null);
    // biome-ignore lint/complexity/noExcessiveCognitiveComplexity: two source kinds and paged owned-collection lookup share one lifecycle.
    void (async () => {
      const current = await getGallery(selected.id, language);
      const [sourcePaths, references] = await Promise.all([
        galleryFiles(current, controller.signal),
        current.type === "COLLECTION" ? listReferences(current.id) : Promise.resolve([]),
      ]);
      const owned: GalleryRecord[] = [];
      let page = 1;
      let pages = 1;
      do {
        const result = await listGalleries(page, userId, {}, { lang: language });
        owned.push(...result.items.filter((item) => item.type === "COLLECTION"));
        pages = result.metadata.total_pages;
        page += 1;
      } while (page <= pages);
      if (controller.signal.aborted) return;
      setGallery(current);
      setPaths(sourcePaths);
      setMemberPaths(
        references
          .filter((reference) => reference.type === "FILE")
          .map((reference) => reference.path),
      );
      setCollections(owned);
    })()
      .catch(() => {
        if (!controller.signal.aborted) setError(getLabel("moments.gallery.loadFailed"));
      })
      .finally(() => {
        if (!controller.signal.aborted) setBusy(false);
      });
    return () => controller.abort();
  }, [selected.id, userId, getLabel, language]);

  const actions = {
    collections,
    canRemove: (path: string): boolean =>
      gallery.type === "COLLECTION" && gallery.ownerId === userId && memberPaths.includes(path),
    add: async (id: string, path: string): Promise<void> => {
      await changeCollectionFile(id, path, true);
      if (id === gallery.id) setMemberPaths((current) => [...new Set([...current, path])]);
    },
    remove: async (path: string): Promise<void> => {
      await changeCollectionFile(gallery.id, path, false);
      setMemberPaths((current) => current.filter((member) => member !== path));
      setPaths((current) => current.filter((member) => member !== path));
    },
    createAndAdd: async (name: string, path: string): Promise<void> => {
      const created = await createGallery({ type: "COLLECTION", name });
      await changeCollectionFile(created.id, path, true);
      setCollections((current) => [...current, created]);
    },
  };
  const owned = gallery.ownerId === userId;
  const ownedCollection = gallery.type === "COLLECTION" && owned;
  const albumDirectory = gallery.type === "ALBUM" ? gallery.uploadDirectory : null;
  const userUploadDirectory = albumDirectory
    ? `${albumDirectory.replace(/\/$/, "")}/${userId}`
    : null;
  const items = galleryItemsFromPaths(paths.map((path) => fileServicePath("/f", path))).map(
    (item, index) => {
      const uploaderId = albumDirectory
        ? galleryUploaderFromPath(paths[index], albumDirectory, userId)
        : null;
      return uploaderId ? { ...item, uploaderId } : item;
    },
  );
  const locations = galleryLocationNames(gallery);
  const locationLabel = locations.join(" · ");
  /** Scans only the uploaded path and refreshes the album listing. */
  // biome-ignore lint/complexity/noExcessiveCognitiveComplexity: upload, metadata scan, and refresh have distinct failure messages.
  const onUploaded = async (file: File): Promise<void> => {
    if (!albumDirectory || !userUploadDirectory) return;
    const uploadedPath = `${userUploadDirectory}/${file.name}`;
    try {
      if (owned) await scanUploadedMedia(gallery.id, uploadedPath);
    } catch {
      setUploadError(getLabel("moments.gallery.uploadScanFailed").replace("{filename}", file.name));
      return;
    }
    try {
      const [updated, nextPaths] = await Promise.all([
        getGallery(gallery.id, language),
        galleryFiles(gallery, new AbortController().signal),
      ]);
      setGallery(updated);
      setPaths(nextPaths);
      setUploadError(null);
    } catch {
      setUploadError(getLabel("moments.gallery.uploadRefreshFailed"));
    }
  };
  /** Creates or verifies the caller's album subdirectory before opening the upload queue. */
  const openUploadDialog = async (): Promise<void> => {
    if (!userUploadDirectory) return;
    try {
      await ensureUploadDirectory(userUploadDirectory);
    } catch {
      setUploadError(getLabel("moments.gallery.uploadDirectoryFailed"));
      return;
    }
    setUploadError(null);
    setUploadOpen(true);
  };
  /** Adds a selected source and refreshes this collection's resolved media. */
  const addSource = async (kind: "file" | "directory", path: string): Promise<void> => {
    try {
      if (kind === "file") await changeCollectionFile(gallery.id, path, true);
      else await addCollectionDirectory(gallery.id, path);
      const [nextPaths, references] = await Promise.all([
        galleryFiles(gallery, new AbortController().signal),
        listReferences(gallery.id),
      ]);
      setPaths(nextPaths);
      setMemberPaths(
        references
          .filter((reference) => reference.type === "FILE")
          .map((reference) => reference.path),
      );
      setError(null);
    } catch {
      setError(getLabel("moments.gallery.addFailed"));
    }
  };
  return (
    <Stack spacing={2} data-testid="moments-gallery-detail">
      <Button onClick={onBack} sx={{ alignSelf: "start" }}>
        Back to galleries
      </Button>
      <Stack direction="row" alignItems="center" justifyContent="space-between">
        <Typography variant="h4">{gallery.name}</Typography>
        {owned && (
          <Button startIcon={<EditIcon />} onClick={() => setEditing(true)}>
            Edit
          </Button>
        )}
      </Stack>
      {gallery.description && <Typography>{gallery.description}</Typography>}
      {locationLabel && (
        <Tooltip title={locationLabel} arrow>
          <Typography color="text.secondary" noWrap sx={{ maxWidth: "100%" }}>
            {getLabel("moments.gallery.locations").replace("{locations}", locationLabel)}
          </Typography>
        </Tooltip>
      )}
      {(owned || userUploadDirectory !== null) && (
        <Stack direction="row" spacing={1} flexWrap="wrap">
          {ownedCollection && (
            <Button onClick={() => setPicker("file")}>{getLabel("moments.gallery.addFile")}</Button>
          )}
          {ownedCollection && (
            <Button onClick={() => setPicker("directory")}>
              {getLabel("moments.gallery.addFolder")}
            </Button>
          )}
          {userUploadDirectory && (
            <Button onClick={() => void openUploadDialog()}>
              {getLabel("moments.gallery.upload")}
            </Button>
          )}
        </Stack>
      )}
      {error && <Alert severity="error">{error}</Alert>}
      {uploadError && <Alert severity="error">{uploadError}</Alert>}
      {busy && <Typography>{getLabel("moments.gallery.loading")}</Typography>}
      {!busy && !error && items.length === 0 && (
        <Typography>{getLabel("moments.gallery.empty")}</Typography>
      )}
      {!busy && !error && items.length > 0 && (
        <Gallery
          items={items}
          layout={gallery.wallRenderStrategy}
          collectionActions={actions}
          maxConcurrent={maxConcurrent}
          imageUiCooldownMs={imageUiCooldownMs}
        />
      )}
      {owned && (
        <GalleryEditorDialog
          open={editing}
          gallery={gallery}
          items={items}
          workingDir={workingDir}
          onClose={() => setEditing(false)}
          onCoverSaved={setGallery}
          onSaved={(updated) => {
            setGallery(updated);
            setEditing(false);
          }}
        />
      )}
      {ownedCollection && (
        <>
          <FileSelectionDialog
            open={picker === "file"}
            initialDirectory={workingDir}
            onClose={() => setPicker(null)}
            onSelect={(path) => void addSource("file", path)}
            request={request}
          />
          <FolderSelectionDialog
            open={picker === "directory"}
            initialDirectory={workingDir}
            onClose={() => setPicker(null)}
            onSelect={(path) => void addSource("directory", path)}
            request={request}
          />
        </>
      )}
      {userUploadDirectory && (
        <UploadDialog
          open={uploadOpen}
          directory={userUploadDirectory}
          onClose={() => setUploadOpen(false)}
          onUploaded={onUploaded}
        />
      )}
    </Stack>
  );
}
