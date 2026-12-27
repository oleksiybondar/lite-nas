import { type Language, useLanguage } from "@lite-nas/language";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import {
  type Dispatch,
  type ReactElement,
  type SetStateAction,
  useEffect,
  useRef,
  useState,
} from "react";
import { GalleryFeedCard } from "./GalleryFeedCard";
import { GallerySearchMediaCard } from "./GallerySearchMediaCard";
import { listGalleries } from "./moments-data";
import type { GalleryMediaType, GalleryRecord, MatchingMedia } from "./schemas";

/** Query and filters shared by initial and paginated semantic requests. */
type SearchFilters = {
  query: string;
  ownerId?: string;
  kind: "" | "ALBUM" | "COLLECTION";
  visibility: "" | "PRIVATE" | "PUBLIC";
  mediaTypes: GalleryMediaType[];
  location: string;
};

/** Feed identity, visibility scope, and actions for semantic result cards. */
type SearchProps = SearchFilters & {
  userId: string;
  scope: "home" | "mine" | "shared";
  onOpen: (gallery: GalleryRecord) => void;
  onEdit: (gallery: GalleryRecord) => void;
  onDeleted: (id: string) => void;
};

/** Independently paginated gallery and photo results from the current search. */
type SearchData = {
  galleries: GalleryRecord[];
  photos: MatchingMedia[];
  galleryPage: number;
  galleryPages: number;
  photoTotal: number;
  incomplete: { gallery: boolean; photo: boolean };
};

/** Validated response returned by the gallery search client. */
type SearchResponse = Awaited<ReturnType<typeof listGalleries>>;

/** Coordinates for one category's next semantic result page. */
type PageRequest = { target: "gallery" | "photo"; page: number; offset?: number };

/** Returns the empty state used when the search filters change. */
function emptySearchData(): SearchData {
  return {
    galleries: [],
    photos: [],
    galleryPage: 1,
    galleryPages: 0,
    photoTotal: 0,
    incomplete: { gallery: false, photo: false },
  };
}

/** Requests semantic results with the same filters for initial and paginated searches. */
function requestResults(
  filters: SearchFilters,
  {
    language,
    page,
    signal,
    mediaOffset,
    resultCategory,
  }: {
    language: Language;
    page: number;
    signal: AbortSignal;
    mediaOffset?: number;
    resultCategory?: "both" | PageRequest["target"];
  },
): Promise<SearchResponse> {
  return listGalleries(
    page,
    filters.ownerId,
    {
      q: filters.query,
      type: filters.kind || undefined,
      visibility: filters.visibility || undefined,
      mediaType: filters.mediaTypes.length ? filters.mediaTypes : undefined,
      location: filters.location || undefined,
    },
    { signal, searchMode: "semantic", mediaOffset, resultCategory, lang: language },
  );
}

/** Replaces the result state with the first page of a search. */
function firstPage(result: SearchResponse): SearchData {
  return {
    galleries: result.items,
    photos: result.matchingMedia?.items ?? [],
    galleryPage: 1,
    galleryPages: result.metadata.total_pages,
    photoTotal: result.matchingMedia?.total ?? 0,
    incomplete: result.semanticIncompleteByCategory ?? {
      gallery: result.semanticIncomplete ?? false,
      photo: result.semanticIncomplete ?? false,
    },
  };
}

/** Appends only the requested result category, preserving the other category's page. */
function appendPage(
  current: SearchData,
  result: SearchResponse,
  { target, page }: PageRequest,
): SearchData {
  const incomplete = {
    ...current.incomplete,
    [target]: result.semanticIncompleteByCategory?.[target] ?? result.semanticIncomplete ?? false,
  };
  if (target === "gallery") {
    return {
      ...current,
      incomplete,
      galleries: [...current.galleries, ...result.items],
      galleryPage: page,
      galleryPages: result.metadata.total_pages,
    };
  }
  return {
    ...current,
    incomplete,
    photos: [...current.photos, ...(result.matchingMedia?.items ?? [])],
    photoTotal: result.matchingMedia?.total ?? 0,
  };
}

/** Selects the independent gallery page and photo offset for the requested category. */
function nextPage(data: SearchData, target: PageRequest["target"]): PageRequest {
  return {
    target,
    page: target === "gallery" ? data.galleryPage + 1 : 1,
    offset: target === "photo" ? data.photos.length : undefined,
  };
}

/** Applies a completed page only while its request remains active. */
function applyPage(
  signal: AbortSignal,
  setData: Dispatch<SetStateAction<SearchData>>,
  result: SearchResponse,
  page: PageRequest,
): void {
  if (!signal.aborted) setData((current) => appendPage(current, result, page));
}

/** Loads one more gallery or photo page and ignores cancelled requests. */
async function loadMoreResults({
  target,
  filters,
  language,
  data,
  setData,
  setBusy,
  setError,
  pendingPage,
}: {
  target: "gallery" | "photo";
  filters: SearchFilters;
  language: Language;
  data: SearchData;
  setData: Dispatch<SetStateAction<SearchData>>;
  setBusy: Dispatch<SetStateAction<boolean>>;
  setError: Dispatch<SetStateAction<boolean>>;
  pendingPage: React.MutableRefObject<AbortController | null>;
}): Promise<void> {
  setBusy(true);
  setError(false);
  const controller = new AbortController();
  pendingPage.current = controller;
  const page = nextPage(data, target);
  try {
    const result = await requestResults(filters, {
      language,
      page: page.page,
      signal: controller.signal,
      mediaOffset: page.offset,
      resultCategory: target,
    });
    applyPage(controller.signal, setData, result, page);
  } catch {
    if (!controller.signal.aborted) setError(true);
  } finally {
    if (!controller.signal.aborted) setBusy(false);
  }
}

/** Resets and loads semantic results when the query, filters, or language changes. */
function useSemanticSearch(filters: SearchFilters, language: Language) {
  const { query, ownerId, kind, visibility, mediaTypes, location } = filters;
  const [data, setData] = useState<SearchData>(emptySearchData);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const pendingPage = useRef<AbortController | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    setData(emptySearchData());
    setError(false);
    setBusy(true);
    void requestResults(
      { query, ownerId, kind, visibility, mediaTypes, location },
      { language, page: 1, signal: controller.signal, resultCategory: "both" },
    )
      .then((result) => {
        if (!controller.signal.aborted) setData(firstPage(result));
      })
      .catch(() => {
        if (!controller.signal.aborted) setError(true);
      })
      .finally(() => {
        if (!controller.signal.aborted) setBusy(false);
      });
    return () => {
      controller.abort();
      pendingPage.current?.abort();
    };
  }, [query, ownerId, kind, visibility, mediaTypes, location, language]);
  const loadMore = (target: "gallery" | "photo") =>
    loadMoreResults({ target, filters, language, data, setData, setBusy, setError, pendingPage });
  return { data, setData, busy, error, loadMore };
}

/** Displays loading, failure, incomplete-index, and empty search states. */
function SemanticStatus({
  busy,
  error,
  incomplete,
  empty,
}: {
  busy: boolean;
  error: boolean;
  incomplete: boolean;
  empty: boolean;
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <>
      {busy && (
        <Typography role="status">{getLabel("moments.searchCalibration.searching")}</Typography>
      )}
      {error && (
        <Alert severity="warning">{getLabel("moments.searchCalibration.searchFailed")}</Alert>
      )}
      {incomplete && (
        <Alert severity="warning">{getLabel("moments.searchCalibration.incomplete")}</Alert>
      )}
      {!busy && !error && empty && (
        <Typography>{getLabel("moments.searchCalibration.noRelated")}</Typography>
      )}
    </>
  );
}

/** Removes a deleted gallery and its links from the currently displayed results. */
function withoutGallery(data: SearchData, id: string): SearchData {
  return {
    ...data,
    galleries: data.galleries.filter((item) => item.id !== id),
    photos: data.photos.map((photo) => ({
      ...photo,
      linkedGalleries: photo.linkedGalleries.filter((gallery) => gallery.id !== id),
    })),
  };
}

/** Displays independently paginated, semantic-only results after literal results. */
export function SemanticSearchResults(props: SearchProps): ReactElement {
  const { getLabel, language } = useLanguage();
  const { data, setData, busy, error, loadMore } = useSemanticSearch(props, language);
  const shown =
    props.scope === "shared"
      ? data.galleries.filter((item) => item.ownerId !== props.userId)
      : data.galleries;
  const shownPhotos = data.photos
    .map((photo) => ({
      ...photo,
      linkedGalleries:
        props.scope === "shared"
          ? photo.linkedGalleries.filter((gallery) => gallery.ownerId !== props.userId)
          : photo.linkedGalleries,
    }))
    .filter((photo) => photo.linkedGalleries.length > 0);
  return (
    <Stack spacing={1.5} data-testid="moments-semantic-results">
      <Typography variant="h6">{getLabel("moments.searchCalibration.related")}</Typography>
      <SemanticStatus
        busy={busy}
        error={error}
        incomplete={data.incomplete.gallery || data.incomplete.photo}
        empty={!shown.length && !shownPhotos.length}
      />
      <Box display="grid" gridTemplateColumns="repeat(auto-fill, minmax(230px, 1fr))" gap={2}>
        {shown.map((gallery) => (
          <GalleryFeedCard
            key={gallery.id}
            gallery={gallery}
            userId={props.userId}
            onOpen={props.onOpen}
            onEdit={props.onEdit}
            onDeleted={(id) => {
              setData((current) => withoutGallery(current, id));
              props.onDeleted(id);
            }}
          />
        ))}
      </Box>
      {data.galleryPage < data.galleryPages && (
        <Button disabled={busy} onClick={() => void loadMore("gallery")}>
          {getLabel("moments.searchCalibration.moreGalleries")}
        </Button>
      )}
      <Box display="grid" gridTemplateColumns="repeat(auto-fill, minmax(210px, 1fr))" gap={2}>
        {shownPhotos.map((photo) => (
          <GallerySearchMediaCard key={photo.path} item={photo} links={photo.linkedGalleries} />
        ))}
      </Box>
      {data.photos.length < data.photoTotal && (
        <Button disabled={busy} onClick={() => void loadMore("photo")}>
          {getLabel("moments.feed.loadMore")}
        </Button>
      )}
    </Stack>
  );
}
