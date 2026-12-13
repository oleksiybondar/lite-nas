import { StandardDialog } from "@lite-nas/dialogs";
import {
  createDirectory,
  FileSelectionDialog,
  FolderSelectionDialog,
  fileServicePath,
  listDirectory,
} from "@lite-nas/file-browser";
import { UploadDialog } from "@lite-nas/file-upload";
import { type Language, useLanguage } from "@lite-nas/language";
import CreateNewFolderOutlinedIcon from "@mui/icons-material/CreateNewFolderOutlined";
import EditIcon from "@mui/icons-material/Edit";
import LanguageIcon from "@mui/icons-material/Language";
import LocalOfferOutlinedIcon from "@mui/icons-material/LocalOfferOutlined";
import UploadFileIcon from "@mui/icons-material/UploadFile";
import Alert from "@mui/material/Alert";
import Button from "@mui/material/Button";
import Divider from "@mui/material/Divider";
import IconButton from "@mui/material/IconButton";
import Stack from "@mui/material/Stack";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useCallback, useEffect, useRef, useState } from "react";
import { request } from "./api";
import { Gallery } from "./Gallery";
import { GalleryEditorDialog } from "./GalleryEditorDialog";
import { GalleryScanControls } from "./GalleryScanControls";
import { GalleryTranslations } from "./GalleryTranslations";
import { galleryItemsFromPaths, galleryUploaderFromPath } from "./gallery-model";
import {
  addCollectionDirectory,
  changeCollectionFile,
  createGallery,
  deleteAlbumFile,
  galleryFiles,
  getGallery,
  listGalleries,
  listGalleryMediaDetails,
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

/** Loads the caller's collection choices in the selected display language. */
async function loadOwnedCollections(
  userId: string,
  language: Language,
  signal: AbortSignal,
): Promise<GalleryRecord[]> {
  const owned: GalleryRecord[] = [];
  let pages = 1;
  for (let page = 1; page <= pages; page += 1) {
    const result = await listGalleries(page, userId, {}, { lang: language, signal });
    owned.push(...result.items.filter((item) => item.type === "COLLECTION"));
    pages = result.metadata.total_pages;
  }
  return owned;
}

/** Loads gallery captions and tags, cancelling superseded requests on refresh. */
function useGalleryMediaDetails(galleryId: string, language: Language) {
  const [mediaDetails, setMediaDetails] = useState<
    Map<string, { caption: string | null; tags: { category: string; value: string }[] }>
  >(new Map());
  const [captionError, setCaptionError] = useState(false);
  const pendingRequest = useRef<AbortController>();
  const refreshMediaDetails = useCallback(() => {
    pendingRequest.current?.abort();
    const controller = new AbortController();
    pendingRequest.current = controller;
    setCaptionError(false);
    void listGalleryMediaDetails(galleryId, language, controller.signal)
      .then((loaded) => {
        if (!controller.signal.aborted) setMediaDetails(loaded);
      })
      .catch(() => {
        if (!controller.signal.aborted) setCaptionError(true);
      });
  }, [galleryId, language]);

  useEffect(() => {
    refreshMediaDetails();
    return () => pendingRequest.current?.abort();
  }, [refreshMediaDetails]);

  return { mediaDetails, captionError, refreshMediaDetails };
}

/** Loads authorized originals for an album or explicit collection membership. */
// biome-ignore lint/complexity/noExcessiveLinesPerFunction: gallery source loading and collection actions form one detail screen.
// biome-ignore lint/complexity/noExcessiveCognitiveComplexity: the owner edit control belongs beside the detail heading.
export function GalleryDetail({
  selected,
  userId,
  maxConcurrent,
  imageUiCooldownMs = defaultImageUiCooldownMs,
  carouselMaxPreviews,
  carouselPreloadCount,
  workingDir,
  onBack,
}: {
  selected: GalleryRecord;
  userId: string;
  maxConcurrent: number;
  imageUiCooldownMs?: number;
  carouselMaxPreviews?: number;
  carouselPreloadCount?: number;
  workingDir: string;
  onBack: () => void;
}): ReactElement {
  const { getLabel, language } = useLanguage();
  const [gallery, setGallery] = useState(selected);
  const sourceGallery = useRef(selected);
  const [paths, setPaths] = useState<string[]>([]);
  const [memberPaths, setMemberPaths] = useState<string[]>([]);
  const [collections, setCollections] = useState<GalleryRecord[]>([]);
  const { mediaDetails, captionError, refreshMediaDetails } = useGalleryMediaDetails(
    selected.id,
    language,
  );
  const [error, setError] = useState<string | null>(null);
  const [uploadError, setUploadError] = useState<string | null>(null);
  const [busy, setBusy] = useState(true);
  const [editing, setEditing] = useState(false);
  const [mediaInfoOpen, setMediaInfoOpen] = useState(false);
  const [translationsOpen, setTranslationsOpen] = useState(false);
  const [picker, setPicker] = useState<"file" | "directory" | null>(null);
  const [uploadOpen, setUploadOpen] = useState(false);
  useEffect(() => setGallery(selected), [selected]);
  useEffect(() => {
    const controller = new AbortController();
    setBusy(true);
    setError(null);
    // GalleryRoute keys this component by ID, so file membership loads once per gallery.
    const source = sourceGallery.current;
    void Promise.all([
      galleryFiles(source, controller.signal),
      source.type === "COLLECTION" ? listReferences(source.id) : Promise.resolve([]),
    ])
      .then(([sourcePaths, references]) => {
        if (controller.signal.aborted) return;
        setPaths(sourcePaths);
        setMemberPaths(
          references
            .filter((reference) => reference.type === "FILE")
            .map((reference) => reference.path),
        );
      })
      .catch(() => {
        if (!controller.signal.aborted) setError("moments.gallery.loadFailed");
      })
      .finally(() => {
        if (!controller.signal.aborted) setBusy(false);
      });
    return () => controller.abort();
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void loadOwnedCollections(userId, language, controller.signal)
      .then((owned) => {
        if (!controller.signal.aborted) setCollections(owned);
      })
      .catch(() => {
        if (!controller.signal.aborted) setError("moments.gallery.loadFailed");
      });
    return () => controller.abort();
  }, [userId, language]);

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
  const canManageAlbumFile = (path: string): boolean =>
    albumDirectory !== null &&
    path.startsWith(`${albumDirectory.replace(/\/$/, "")}/`) &&
    (owned || galleryUploaderFromPath(path, albumDirectory) === userId);
  const albumActions = albumDirectory
    ? {
        canDelete: canManageAlbumFile,
        deleteFile: async (path: string): Promise<void> => {
          await deleteAlbumFile(gallery.id, path);
          setPaths((current) => current.filter((entry) => entry !== path));
          refreshMediaDetails();
        },
      }
    : undefined;
  const items = galleryItemsFromPaths(paths.map((path) => fileServicePath("/f", path))).map(
    (item, index) => {
      const uploaderId = albumDirectory
        ? galleryUploaderFromPath(paths[index], albumDirectory, userId)
        : null;
      return {
        ...item,
        uploaderId: uploaderId ?? undefined,
        caption: mediaDetails.get(paths[index])?.caption ?? undefined,
        tags: mediaDetails.get(paths[index])?.tags ?? [],
      };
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
      await scanUploadedMedia(gallery.id, uploadedPath);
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
      <Stack
        direction="row"
        alignItems="center"
        justifyContent="space-between"
        useFlexGap
        flexWrap="wrap"
        gap={1}
      >
        <Typography variant="h4" sx={{ minWidth: 0, overflowWrap: "anywhere" }}>
          {gallery.name}
        </Typography>
        {(owned || userUploadDirectory !== null) && (
          <Stack direction="row" spacing={0.5} alignItems="center">
            {owned && (
              <>
                <Tooltip title={getLabel("moments.feed.edit")} arrow>
                  <IconButton
                    color="primary"
                    aria-label={getLabel("moments.feed.edit")}
                    onClick={() => setEditing(true)}
                  >
                    <EditIcon />
                  </IconButton>
                </Tooltip>
                <Tooltip title={getLabel("moments.editor.mediaInfo")} arrow>
                  <IconButton
                    color="primary"
                    aria-label={getLabel("moments.editor.mediaInfo")}
                    onClick={() => setMediaInfoOpen(true)}
                  >
                    <LocalOfferOutlinedIcon />
                  </IconButton>
                </Tooltip>
                <Tooltip title={getLabel("moments.translation.title")} arrow>
                  <IconButton
                    color="primary"
                    aria-label={getLabel("moments.translation.title")}
                    onClick={() => setTranslationsOpen(true)}
                  >
                    <LanguageIcon />
                  </IconButton>
                </Tooltip>
              </>
            )}
            {owned && (ownedCollection || userUploadDirectory !== null) && (
              <Divider orientation="vertical" flexItem sx={{ mx: 0.5 }} />
            )}
            {ownedCollection && (
              <>
                <Tooltip title={getLabel("moments.gallery.addFile")} arrow>
                  <IconButton
                    color="primary"
                    aria-label={getLabel("moments.gallery.addFile")}
                    onClick={() => setPicker("file")}
                  >
                    <UploadFileIcon />
                  </IconButton>
                </Tooltip>
                <Tooltip title={getLabel("moments.gallery.addFolder")} arrow>
                  <IconButton
                    color="primary"
                    aria-label={getLabel("moments.gallery.addFolder")}
                    onClick={() => setPicker("directory")}
                  >
                    <CreateNewFolderOutlinedIcon />
                  </IconButton>
                </Tooltip>
              </>
            )}
            {userUploadDirectory && (
              <Tooltip title={getLabel("moments.gallery.upload")} arrow>
                <IconButton
                  color="primary"
                  aria-label={getLabel("moments.gallery.upload")}
                  onClick={() => void openUploadDialog()}
                >
                  <UploadFileIcon />
                </IconButton>
              </Tooltip>
            )}
          </Stack>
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
      {error && <Alert severity="error">{getLabel(error)}</Alert>}
      {captionError && (
        <Alert severity="warning">{getLabel("moments.gallery.captionsLoadFailed")}</Alert>
      )}
      {uploadError && <Alert severity="error">{uploadError}</Alert>}
      {busy && <Typography>{getLabel("moments.gallery.loading")}</Typography>}
      {!busy && !error && items.length === 0 && (
        <Typography>{getLabel("moments.gallery.empty")}</Typography>
      )}
      {!busy && !error && items.length > 0 && (
        <Gallery
          items={items}
          layout={gallery.wallRenderStrategy}
          albumActions={albumActions}
          collectionActions={actions}
          maxConcurrent={maxConcurrent}
          imageUiCooldownMs={imageUiCooldownMs}
          carouselMaxPreviews={carouselMaxPreviews}
          carouselPreloadCount={carouselPreloadCount}
          imageAI={
            owned || albumDirectory
              ? {
                  galleryId: gallery.id,
                  canManage: (item) =>
                    owned || canManageAlbumFile(decodeURIComponent(item.url.slice(2))),
                  onCaptionUpdated: refreshMediaDetails,
                }
              : undefined
          }
        />
      )}
      {owned && (
        <>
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
          <StandardDialog
            open={mediaInfoOpen}
            onClose={() => setMediaInfoOpen(false)}
            fullWidth
            maxWidth="lg"
            title={getLabel("moments.editor.mediaInfo")}
            closeLabel={getLabel("moments.editor.closeMediaInfo")}
          >
            <GalleryScanControls
              galleryId={gallery.id}
              galleryType={gallery.type}
              open={mediaInfoOpen}
            />
          </StandardDialog>
          <StandardDialog
            open={translationsOpen}
            onClose={() => setTranslationsOpen(false)}
            fullWidth
            maxWidth="lg"
            title={getLabel("moments.translation.title")}
            closeLabel={getLabel("moments.editor.closeTranslations")}
          >
            {translationsOpen && (
              <GalleryTranslations galleryId={gallery.id} open={translationsOpen} />
            )}
          </StandardDialog>
        </>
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
