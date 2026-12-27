// biome-ignore-all lint/complexity/noExcessiveCognitiveComplexity: the feed keeps pagination, filters, and create/edit modal transitions together.

import { useLanguage } from "@lite-nas/language";
import AddCircleOutlineIcon from "@mui/icons-material/AddCircleOutline";
import FilterAltOffOutlinedIcon from "@mui/icons-material/FilterAltOffOutlined";
import SearchIcon from "@mui/icons-material/Search";
import Alert from "@mui/material/Alert";
import Autocomplete from "@mui/material/Autocomplete";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Checkbox from "@mui/material/Checkbox";
import FormControl from "@mui/material/FormControl";
import IconButton from "@mui/material/IconButton";
import InputLabel from "@mui/material/InputLabel";
import ListItemText from "@mui/material/ListItemText";
import MenuItem from "@mui/material/MenuItem";
import Select from "@mui/material/Select";
import Stack from "@mui/material/Stack";
import TextField from "@mui/material/TextField";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useCallback, useEffect, useRef, useState } from "react";
import { GalleryEditorDialog } from "./GalleryEditorDialog";
import { GalleryFeedCard } from "./GalleryFeedCard";
import { GallerySearchMediaCard } from "./GallerySearchMediaCard";
import { listGalleries, listKnownLocations } from "./moments-data";
import { SemanticSearchResults } from "./SemanticSearchResults";
import {
  type GalleryMediaType,
  type GalleryRecord,
  galleryMediaTypeSchema,
  galleryMediaTypeSelectionSchema,
  type MatchingMedia,
} from "./schemas";

/** Feed scope selected in the Moments header. */
export type GalleryFeedScope = "home" | "mine" | "shared";

/** Labels used by the multi-select while the API keeps stable media values. */
const mediaTypeLabelKeys: Record<GalleryMediaType, string> = {
  IMAGE: "image",
  VIDEO: "video",
  AUDIO: "audio",
  LIVE_PHOTO: "livePhoto",
  OTHER: "other",
};

/** Lists real, paged gallery metadata and opens an album or collection. */
// biome-ignore lint/complexity/noExcessiveLinesPerFunction: feed cards, pagination, and create entry point form one screen.
export function GalleryFeed({
  scope,
  userId,
  workingDir,
  disableE5Vectors,
  disableImmediateSearch,
  searchSubmitCooldownMs,
  onOpen,
}: {
  scope: GalleryFeedScope;
  userId: string;
  workingDir: string;
  disableE5Vectors: boolean;
  disableImmediateSearch: boolean;
  searchSubmitCooldownMs: number;
  onOpen: (gallery: GalleryRecord) => void;
}): ReactElement {
  const { getLabel, language } = useLanguage();
  const [items, setItems] = useState<GalleryRecord[]>([]);
  const [mediaMatches, setMediaMatches] = useState<MatchingMedia[]>([]);
  const [mediaTotal, setMediaTotal] = useState(0);
  const [mediaBusy, setMediaBusy] = useState(false);
  const [mediaError, setMediaError] = useState<string | null>(null);
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(1);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<GalleryRecord | null>(null);
  const [semanticRevision, setSemanticRevision] = useState(0);
  const [editorOpen, setEditorOpen] = useState(false);
  const [searchDraft, setSearchDraft] = useState("");
  const [search, setSearch] = useState("");
  const [kind, setKind] = useState<"" | "ALBUM" | "COLLECTION">("");
  const [visibility, setVisibility] = useState<"" | "PRIVATE" | "PUBLIC">("");
  const [mediaTypes, setMediaTypes] = useState<GalleryMediaType[]>([]);
  const [location, setLocation] = useState("");
  const [locationDraft, setLocationDraft] = useState("");
  const [locationOpen, setLocationOpen] = useState(false);
  const [locationOptions, setLocationOptions] = useState<string[]>([]);
  const [locationOffset, setLocationOffset] = useState(0);
  const [locationHasMore, setLocationHasMore] = useState(false);
  const [locationBusy, setLocationBusy] = useState(false);
  const sentinel = useRef<HTMLDivElement>(null);
  const requestVersion = useRef(0);
  const previousLanguage = useRef(language);
  useEffect(() => {
    if (!locationOpen) return;
    const controller = new AbortController();
    setLocationBusy(true);
    void listKnownLocations(locationDraft, locationOffset, controller.signal)
      .then((result) => {
        if (controller.signal.aborted) return;
        setLocationOptions((current) =>
          locationOffset === 0 ? result.items : [...current, ...result.items],
        );
        setLocationHasMore(result.hasMore);
      })
      .catch(() => {
        if (!controller.signal.aborted) setLocationHasMore(false);
      })
      .finally(() => {
        if (!controller.signal.aborted) setLocationBusy(false);
      });
    return () => controller.abort();
  }, [locationOpen, locationDraft, locationOffset]);
  useEffect(() => {
    if (previousLanguage.current === language) return;
    previousLanguage.current = language;
    requestVersion.current += 1;
    setPage(1);
    setPages(1);
  }, [language]);
  const resetFeed = (): void => {
    requestVersion.current += 1;
    setPage(1);
    setPages(1);
    setItems([]);
    setMediaMatches([]);
    setMediaTotal(0);
    setMediaBusy(false);
    setMediaError(null);
  };
  const applySearch = useCallback(
    (draft: string): void => {
      const value = draft.trim();
      if (value === search) return;
      requestVersion.current += 1;
      setSearch(value);
      setPage(1);
      setPages(1);
      setItems([]);
      setMediaMatches([]);
      setMediaTotal(0);
      setMediaBusy(false);
      setMediaError(null);
    },
    [search],
  );
  useEffect(() => {
    if (disableImmediateSearch) return;
    const timer = window.setTimeout(
      () => applySearch(searchDraft),
      searchSubmitCooldownMs > 0 ? searchSubmitCooldownMs : 250,
    );
    return () => window.clearTimeout(timer);
  }, [searchDraft, searchSubmitCooldownMs, disableImmediateSearch, applySearch]);
  useEffect(() => {
    let active = true;
    const controller = new AbortController();
    setBusy(true);
    setError(null);
    void listGalleries(
      page,
      scope === "mine" ? userId : undefined,
      {
        q: search || undefined,
        type: kind || undefined,
        visibility: visibility || undefined,
        mediaType: mediaTypes.length > 0 ? mediaTypes : undefined,
        location: location.trim() || undefined,
      },
      {
        signal: controller.signal,
        disableE5Vectors,
        lang: language,
        searchMode: search ? "literal" : undefined,
      },
    )
      .then((result) => {
        if (!active) return;
        setPages(result.metadata.total_pages);
        setItems((previous) => (page === 1 ? result.items : [...previous, ...result.items]));
        if (page === 1) {
          setMediaMatches(result.matchingMedia?.items ?? []);
          setMediaTotal(result.matchingMedia?.total ?? 0);
        }
      })
      .catch(() => {
        if (active) setError(getLabel("moments.feed.loadFailed"));
      })
      .finally(() => {
        if (active) setBusy(false);
      });
    return () => {
      active = false;
      controller.abort();
    };
  }, [
    page,
    scope,
    userId,
    search,
    kind,
    visibility,
    mediaTypes,
    location,
    disableE5Vectors,
    language,
    getLabel,
  ]);
  useEffect(() => {
    if (busy || page >= pages || !sentinel.current || typeof IntersectionObserver === "undefined")
      return;
    const observer = new IntersectionObserver(([entry]) => {
      if (entry.isIntersecting) setPage(page + 1);
    });
    observer.observe(sentinel.current);
    return () => observer.disconnect();
  }, [busy, page, pages]);
  const shown = scope === "shared" ? items.filter((item) => item.ownerId !== userId) : items;
  const shownCollections = shown.filter((item) => item.type === "COLLECTION");
  const shownAlbums = shown.filter((item) => item.type === "ALBUM");
  const shownMedia = mediaMatches
    .map((item) => ({
      ...item,
      linkedGalleries:
        scope === "shared"
          ? item.linkedGalleries.filter((gallery) => gallery.ownerId !== userId)
          : item.linkedGalleries,
    }))
    .filter((item) => item.linkedGalleries.length > 0);
  const hasMediaSearch = Boolean(search || location.trim());
  const title = getLabel(`moments.feed.${scope}`);
  /** Loads the next image page without disturbing gallery pagination. */
  const loadMoreMedia = async (): Promise<void> => {
    const version = requestVersion.current;
    setMediaBusy(true);
    setMediaError(null);
    try {
      const result = await listGalleries(
        1,
        scope === "mine" ? userId : undefined,
        {
          q: search || undefined,
          type: kind || undefined,
          visibility: visibility || undefined,
          mediaType: mediaTypes.length > 0 ? mediaTypes : undefined,
          location: location.trim() || undefined,
        },
        {
          mediaOffset: mediaMatches.length,
          disableE5Vectors,
          lang: language,
          searchMode: search ? "literal" : undefined,
        },
      );
      if (version !== requestVersion.current) return;
      setMediaMatches((previous) => [...previous, ...(result.matchingMedia?.items ?? [])]);
      setMediaTotal(result.matchingMedia?.total ?? 0);
    } catch {
      if (version === requestVersion.current)
        setMediaError(getLabel("moments.feed.morePhotosFailed"));
    } finally {
      if (version === requestVersion.current) setMediaBusy(false);
    }
  };
  return (
    <Stack spacing={2} data-testid="moments-gallery-feed">
      <Stack direction="row" justifyContent="space-between" alignItems="center">
        <Typography variant="h5">{title}</Typography>
        <Tooltip title={getLabel("moments.editor.createTitle")} arrow>
          <IconButton
            aria-label={getLabel("moments.editor.createTitle")}
            onClick={() => {
              setEditing(null);
              setCreating(true);
            }}
          >
            <AddCircleOutlineIcon />
          </IconButton>
        </Tooltip>
      </Stack>
      <Stack direction="row" spacing={1} useFlexGap flexWrap="wrap" alignItems="center">
        <Box
          component="form"
          onSubmit={(event) => {
            event.preventDefault();
            applySearch(searchDraft);
          }}
          sx={{ display: "flex", gap: 1, flexGrow: 1, minWidth: 230 }}
        >
          <TextField
            label={getLabel("moments.feed.search")}
            value={searchDraft}
            onChange={(event) => setSearchDraft(event.target.value)}
            size="small"
            sx={{ minWidth: 0, flexGrow: 1 }}
          />
          {disableImmediateSearch && (
            <Button type="submit" variant="contained" startIcon={<SearchIcon />}>
              {getLabel("moments.feed.searchSubmit")}
            </Button>
          )}
        </Box>
        <TextField
          select
          label={getLabel("moments.feed.type")}
          value={kind}
          onChange={(event) => {
            setKind(event.target.value as typeof kind);
            resetFeed();
          }}
          size="small"
          sx={{ minWidth: 145 }}
        >
          <MenuItem value="">{getLabel("moments.feed.allTypes")}</MenuItem>
          <MenuItem value="ALBUM">{getLabel("moments.feed.albums")}</MenuItem>
          <MenuItem value="COLLECTION">{getLabel("moments.feed.collections")}</MenuItem>
        </TextField>
        <TextField
          select
          label={getLabel("moments.feed.visibility")}
          value={visibility}
          onChange={(event) => {
            setVisibility(event.target.value as typeof visibility);
            resetFeed();
          }}
          size="small"
          sx={{ minWidth: 150 }}
        >
          <MenuItem value="">{getLabel("moments.feed.anyVisibility")}</MenuItem>
          <MenuItem value="PRIVATE">{getLabel("moments.feed.private")}</MenuItem>
          <MenuItem value="PUBLIC">{getLabel("moments.feed.public")}</MenuItem>
        </TextField>
        <FormControl size="small" sx={{ minWidth: 180, maxWidth: 300 }}>
          <InputLabel id="moments-media-type-label" shrink>
            {getLabel("moments.feed.mediaType")}
          </InputLabel>
          <Select
            labelId="moments-media-type-label"
            label={getLabel("moments.feed.mediaType")}
            multiple
            displayEmpty
            value={mediaTypes}
            renderValue={(selected) =>
              selected.length === 0
                ? getLabel("moments.feed.anyMedia")
                : selected
                    .map((value) =>
                      getLabel(`moments.feed.mediaLabels.${mediaTypeLabelKeys[value]}`),
                    )
                    .join(", ")
            }
            onChange={(event) => {
              const parsed = galleryMediaTypeSelectionSchema.safeParse(event.target.value);
              if (!parsed.success) return;
              setMediaTypes(parsed.data);
              resetFeed();
            }}
          >
            {galleryMediaTypeSchema.options.map((value) => (
              <MenuItem key={value} value={value}>
                <Checkbox checked={mediaTypes.includes(value)} size="small" />
                <ListItemText
                  primary={getLabel(`moments.feed.mediaLabels.${mediaTypeLabelKeys[value]}`)}
                />
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <Autocomplete
          options={locationOptions}
          value={location || null}
          inputValue={locationDraft}
          open={locationOpen}
          loading={locationBusy}
          filterOptions={(options) => options}
          onOpen={() => {
            setLocationOpen(true);
            setLocationBusy(true);
          }}
          onClose={() => {
            setLocationOpen(false);
            setLocationBusy(false);
          }}
          onInputChange={(_, value, reason) => {
            if (reason !== "input") return;
            setLocationDraft(value);
            setLocationOptions([]);
            setLocationHasMore(false);
            setLocationOffset(0);
            setLocationBusy(true);
          }}
          onChange={(_, value) => {
            setLocation(value ?? "");
            setLocationDraft(value ?? "");
            setLocationOpen(false);
            setLocationBusy(false);
            resetFeed();
          }}
          slotProps={{
            listbox: {
              onScroll: (event) => {
                const list = event.currentTarget;
                if (
                  locationHasMore &&
                  !locationBusy &&
                  list.scrollTop + list.clientHeight >= list.scrollHeight - 24
                )
                  setLocationOffset(locationOptions.length);
              },
            },
          }}
          noOptionsText={getLabel("moments.feed.noLocations")}
          loadingText={getLabel("moments.feed.loadingLocations")}
          renderInput={(params) => (
            <TextField {...params} label={getLabel("moments.feed.locationLabel")} size="small" />
          )}
          sx={{ minWidth: 180 }}
        />
        <Tooltip title={getLabel("moments.feed.clearFilters")} arrow>
          <IconButton
            aria-label={getLabel("moments.feed.clearFilters")}
            onClick={() => {
              setSearchDraft("");
              setSearch("");
              setKind("");
              setVisibility("");
              setMediaTypes([]);
              setLocation("");
              setLocationDraft("");
              setLocationOptions([]);
              setLocationOpen(false);
              setLocationBusy(false);
              resetFeed();
            }}
          >
            <FilterAltOffOutlinedIcon />
          </IconButton>
        </Tooltip>
      </Stack>
      {error && <Alert severity="error">{error}</Alert>}
      {shown.length === 0 && !busy && !error && page >= pages && (
        <Typography>{getLabel("moments.feed.noGalleries")}</Typography>
      )}
      {shownCollections.length > 0 && (
        <GalleryFeedSection
          title={getLabel("moments.feed.collections")}
          galleries={shownCollections}
          userId={userId}
          onOpen={onOpen}
          onDeleted={(id) => {
            setItems((current) => current.filter((item) => item.id !== id));
            setMediaMatches((current) =>
              current.map((item) => ({
                ...item,
                linkedGalleries: item.linkedGalleries.filter((linked) => linked.id !== id),
              })),
            );
          }}
          onEdit={(gallery) => {
            setEditing(gallery);
            setEditorOpen(true);
          }}
        />
      )}
      {shownAlbums.length > 0 && (
        <GalleryFeedSection
          title={getLabel("moments.feed.albums")}
          galleries={shownAlbums}
          userId={userId}
          onOpen={onOpen}
          onDeleted={(id) => {
            setItems((current) => current.filter((item) => item.id !== id));
            setMediaMatches((current) =>
              current.map((item) => ({
                ...item,
                linkedGalleries: item.linkedGalleries.filter((linked) => linked.id !== id),
              })),
            );
          }}
          onEdit={(gallery) => {
            setEditing(gallery);
            setEditorOpen(true);
          }}
        />
      )}
      {hasMediaSearch && (
        <Stack spacing={1.5} data-testid="moments-media-search-results">
          <Typography variant="h6">
            {getLabel("moments.feed.photos")} {scope === "shared" ? "" : `(${mediaTotal})`}
          </Typography>
          {shownMedia.length === 0 && !busy && !mediaBusy && (
            <Typography>{getLabel("moments.feed.noPhotos")}</Typography>
          )}
          <Box display="grid" gridTemplateColumns="repeat(auto-fill, minmax(210px, 1fr))" gap={2}>
            {shownMedia.map((item) => (
              <GallerySearchMediaCard key={item.path} item={item} links={item.linkedGalleries} />
            ))}
          </Box>
          {mediaError && <Alert severity="error">{mediaError}</Alert>}
          {mediaMatches.length < mediaTotal && mediaMatches.length < 100000 && (
            <Button
              disabled={mediaBusy}
              onClick={() => void loadMoreMedia()}
              sx={{ alignSelf: "start" }}
            >
              {mediaBusy
                ? getLabel("moments.feed.loadingPhotos")
                : getLabel("moments.feed.loadMore")}
            </Button>
          )}
        </Stack>
      )}
      {search && !disableE5Vectors && (
        <SemanticSearchResults
          key={JSON.stringify([
            search,
            scope,
            userId,
            kind,
            visibility,
            mediaTypes,
            location,
            language,
            semanticRevision,
          ])}
          query={search}
          userId={userId}
          ownerId={scope === "mine" ? userId : undefined}
          scope={scope}
          kind={kind}
          visibility={visibility}
          mediaTypes={mediaTypes}
          location={location.trim()}
          onOpen={onOpen}
          onEdit={(gallery) => {
            setEditing(gallery);
            setEditorOpen(true);
          }}
          onDeleted={(id) => {
            setMediaMatches((current) =>
              current.map((item) => ({
                ...item,
                linkedGalleries: item.linkedGalleries.filter((linked) => linked.id !== id),
              })),
            );
          }}
        />
      )}
      <Box ref={sentinel} minHeight={8} />
      {typeof IntersectionObserver === "undefined" && page < pages && !busy && (
        <Button onClick={() => setPage((current) => current + 1)}>
          {getLabel("moments.feed.loadMore")}
        </Button>
      )}
      {busy && <Typography>{getLabel("moments.feed.loadingGalleries")}</Typography>}
      <GalleryEditorDialog
        open={creating || editorOpen}
        gallery={editing ?? undefined}
        workingDir={workingDir}
        onClose={() => {
          setCreating(false);
          setEditorOpen(false);
        }}
        onCoverSaved={(saved) => {
          setEditing(saved);
          setItems((current) => current.map((item) => (item.id === saved.id ? saved : item)));
        }}
        onSaved={(gallery) => {
          if (editing) {
            setItems((current) => current.map((item) => (item.id === gallery.id ? gallery : item)));
            setSemanticRevision((current) => current + 1);
            setEditing(gallery);
            setEditorOpen(false);
          } else {
            setCreating(false);
            onOpen(gallery);
          }
        }}
      />
    </Stack>
  );
}

/** Renders one ordered group of collection cards with the feed's shared actions. */
function GalleryFeedSection({
  title,
  galleries,
  userId,
  onOpen,
  onEdit,
  onDeleted,
}: {
  title: string;
  galleries: readonly GalleryRecord[];
  userId: string;
  onOpen: (gallery: GalleryRecord) => void;
  onEdit: (gallery: GalleryRecord) => void;
  onDeleted: (id: string) => void;
}): ReactElement {
  return (
    <Stack spacing={1.5}>
      <Typography variant="h6">{title}</Typography>
      <Box display="grid" gridTemplateColumns="repeat(auto-fill, minmax(230px, 1fr))" gap={2}>
        {galleries.map((gallery) => (
          <GalleryFeedCard
            key={gallery.id}
            gallery={gallery}
            userId={userId}
            onOpen={onOpen}
            onDeleted={onDeleted}
            onEdit={onEdit}
          />
        ))}
      </Box>
    </Stack>
  );
}
