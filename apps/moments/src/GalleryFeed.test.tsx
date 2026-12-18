// @vitest-environment jsdom

import { languageStorageKey, useLanguage } from "@lite-nas/language";
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { GalleryFeed } from "./GalleryFeed";
import { listGalleries, listKnownLocations } from "./moments-data";
import type { GalleryRecord } from "./schemas";
import { renderWithLanguage as render } from "./test-utils/language";

vi.mock("./moments-data", () => ({
  listGalleries: vi.fn(),
  listKnownLocations: vi.fn(),
  createGallery: vi.fn(),
  listReferences: vi.fn(),
  addCollectionDirectory: vi.fn(),
  removeCollectionDirectory: vi.fn(),
}));
vi.mock("./GalleryCover", () => ({ GalleryCover: () => <div aria-hidden="true" /> }));
vi.mock("./GalleryEditorDialog", () => ({
  GalleryEditorDialog: ({
    open,
    gallery,
    onClose,
    onSaved,
  }: {
    open: boolean;
    gallery?: GalleryRecord;
    onClose: () => void;
    onSaved: (gallery: GalleryRecord) => void;
  }) =>
    open && (
      <div>
        <button
          type="button"
          onClick={() => onSaved(gallery ? { ...gallery, name: "Edited album" } : album)}
        >
          {gallery ? "Save gallery changes" : "Create gallery"}
        </button>
        <button type="button" onClick={onClose}>
          Cancel creation
        </button>
      </div>
    ),
}));

const album: GalleryRecord = {
  id: "00000000-0000-4000-8000-000000000001",
  type: "ALBUM",
  name: "First album",
  description: "",
  ownerId: "alice",
  visibility: "PRIVATE",
  uploadDirectory: "/NASPool/Photos",
  wallRenderStrategy: "masonry",
  thumbnailImageUrl: null,
  thumbnailPath: null,
  createdAt: "2026-10-26T00:00:00Z",
  updatedAt: "2026-10-26T00:00:00Z",
};

const placeNames = ["Copenhagen, Denmark", "Drammen, Norway", "Valbrottveien, Drammen, Norway"];
const placeSummary = placeNames.join(" · ");
const albumWithPlaces: GalleryRecord = {
  ...album,
  tags: placeNames.map((value) => ({
    id: album.id,
    type: "AUTO",
    category: "LOCATION",
    value,
    count: 1,
  })),
};

/** Prepares the first gallery page returned to feed tests. */
function mockFirstPage(items: GalleryRecord[]): void {
  vi.mocked(listGalleries).mockResolvedValue({
    items,
    metadata: { page: 1, size: 20, total_count: items.length, total_pages: items.length ? 1 : 0 },
  });
}

/** Renders the home feed with its standard test identity and directory. */
function renderHomeFeed(onOpen = vi.fn()): void {
  render(
    <GalleryFeed
      scope="home"
      userId="alice"
      workingDir="/home"
      disableE5Vectors={false}
      disableImmediateSearch={false}
      searchSubmitCooldownMs={0}
      onOpen={onOpen}
    />,
  );
}

/** Supplies the default search feature flags to direct feed renders. */
const defaultSearchFeatureFlags = {
  disableE5Vectors: false,
  disableImmediateSearch: false,
  searchSubmitCooldownMs: 0,
};

/** Changes the language used by the feed's gallery requests. */
function SwitchLanguage() {
  const { setLanguage } = useLanguage();
  return (
    <button type="button" onClick={() => setLanguage("uk")}>
      Use Ukrainian
    </button>
  );
}

beforeEach(() => {
  window.localStorage.setItem(languageStorageKey, "en");
  mockFirstPage([]);
  vi.mocked(listKnownLocations).mockResolvedValue({
    items: ["Copenhagen, Denmark"],
    hasMore: false,
  });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.unstubAllGlobals();
  window.localStorage.removeItem(languageStorageKey);
  window.history.replaceState({}, "", "/");
});

test.each([
  { path: "/", href: `/galleries/${album.id}` },
  { path: "/apps/moments/", href: `/apps/moments/galleries/${album.id}` },
])("gallery cards expose a copyable link under $path", async ({ path, href }) => {
  window.history.replaceState({}, "", path);
  mockFirstPage([album]);
  renderHomeFeed();
  expect((await screen.findByText("First album")).closest("a")?.getAttribute("href")).toBe(href);
});

test("gallery card locations stay on one line", async () => {
  mockFirstPage([albumWithPlaces]);
  renderHomeFeed();
  const summary = await screen.findByText(placeSummary);
  expect(summary.classList.contains("MuiTypography-noWrap")).toBe(true);
});

test("switching language reloads translated gallery names in the feed", async () => {
  vi.mocked(listGalleries).mockImplementation(async (_page, _owner, _filters, options) => ({
    items: [{ ...album, name: options?.lang === "uk" ? "Український альбом" : "First album" }],
    metadata: { page: 1, size: 50, total_count: 1, total_pages: 1 },
  }));
  render(
    <>
      <SwitchLanguage />
      <GalleryFeed
        scope="home"
        userId="alice"
        workingDir="/home"
        {...defaultSearchFeatureFlags}
        onOpen={vi.fn()}
      />
    </>,
  );
  await screen.findByText("First album");
  fireEvent.click(screen.getByRole("button", { name: "Use Ukrainian" }));
  expect(await screen.findByText("Український альбом")).toBeTruthy();
});

test("switching language keeps gallery cards visible while translations load", async () => {
  vi.mocked(listGalleries)
    .mockResolvedValueOnce({
      items: [album],
      metadata: { page: 1, size: 50, total_count: 1, total_pages: 1 },
    })
    .mockImplementationOnce(() => new Promise(() => undefined));
  render(
    <>
      <SwitchLanguage />
      <GalleryFeed
        scope="home"
        userId="alice"
        workingDir="/home"
        {...defaultSearchFeatureFlags}
        onOpen={vi.fn()}
      />
    </>,
  );
  await screen.findByText("First album");
  fireEvent.click(screen.getByRole("button", { name: "Use Ukrainian" }));
  expect(screen.getByText("First album")).toBeTruthy();
});

test("gallery card hover reveals every location", async () => {
  mockFirstPage([albumWithPlaces]);
  renderHomeFeed();
  fireEvent.mouseOver(await screen.findByText(placeSummary));
  expect((await screen.findByRole("tooltip")).textContent).toBe(placeSummary);
});

test("home feed loads the next backend page when its end becomes visible", async () => {
  let enter: IntersectionObserverCallback | undefined;
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      constructor(callback: IntersectionObserverCallback) {
        enter = callback;
      }
      observe(): void {}
      disconnect(): void {}
    },
  );
  vi.mocked(listGalleries)
    .mockResolvedValueOnce({
      items: [album],
      metadata: { page: 1, size: 20, total_count: 21, total_pages: 2 },
    })
    .mockResolvedValueOnce({
      items: [{ ...album, id: "00000000-0000-4000-8000-000000000002", name: "Second album" }],
      metadata: { page: 2, size: 20, total_count: 21, total_pages: 2 },
    });
  render(
    <GalleryFeed
      scope="home"
      userId="alice"
      workingDir="/NASPool/Photos"
      {...defaultSearchFeatureFlags}
      onOpen={vi.fn()}
    />,
  );
  await screen.findByText("First album");
  await waitFor(() => expect(enter).toBeDefined());
  const notify = enter;
  if (!notify) throw new Error("Feed pagination observer was not installed.");
  act(() =>
    notify([{ isIntersecting: true } as IntersectionObserverEntry], {} as IntersectionObserver),
  );
  expect(await screen.findByText("Second album", {}, { timeout: 10000 })).toBeTruthy();
}, 15000);

test("shared feed excludes the signed-in user's galleries", async () => {
  mockFirstPage([album]);
  render(
    <GalleryFeed
      scope="shared"
      userId="alice"
      workingDir="/NASPool/Photos"
      {...defaultSearchFeatureFlags}
      onOpen={vi.fn()}
    />,
  );
  expect(await screen.findByText("No galleries yet.", {}, { timeout: 10000 })).toBeTruthy();
}, 15000);

test("Load more continues pagination when intersection observation is unavailable", async () => {
  vi.stubGlobal("IntersectionObserver", undefined);
  vi.mocked(listGalleries)
    .mockResolvedValueOnce({
      items: [album],
      metadata: { page: 1, size: 20, total_count: 21, total_pages: 2 },
    })
    .mockResolvedValueOnce({
      items: [{ ...album, id: "00000000-0000-4000-8000-000000000002", name: "Second album" }],
      metadata: { page: 2, size: 20, total_count: 21, total_pages: 2 },
    });
  renderHomeFeed();
  fireEvent.click(await screen.findByRole("button", { name: "Load more photos" }));
  expect(await screen.findByText("Second album")).toBeTruthy();
});

test("feed search sends its query to the paged gallery API", async () => {
  renderHomeFeed();
  fireEvent.change(screen.getByLabelText("Search galleries"), { target: { value: "beach" } });
  await waitFor(() =>
    expect(listGalleries).toHaveBeenCalledWith(
      1,
      undefined,
      expect.objectContaining({ q: "beach" }),
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    ),
  );
});

test("literal results appear while related search is still running", async () => {
  let finishSemantic: (value: Awaited<ReturnType<typeof listGalleries>>) => void = () => {};
  const pending = new Promise<Awaited<ReturnType<typeof listGalleries>>>((resolve) => {
    finishSemantic = resolve;
  });
  vi.mocked(listGalleries).mockImplementation(async (_page, _owner, filters, options) => {
    if (options?.searchMode === "semantic") return pending;
    const items = filters?.q ? [album] : [];
    return {
      items,
      metadata: { page: 1, size: 50, total_count: items.length, total_pages: items.length },
    };
  });
  renderHomeFeed();
  fireEvent.change(screen.getByLabelText("Search galleries"), { target: { value: "dog" } });
  expect(await screen.findByText("First album")).toBeTruthy();
  expect(screen.getByText("Finding related results…")).toBeTruthy();
  await act(async () =>
    finishSemantic({
      items: [{ ...album, id: "00000000-0000-4000-8000-000000000002", name: "Related album" }],
      metadata: { page: 1, size: 50, total_count: 1, total_pages: 1 },
    }),
  );
  expect(await screen.findByText("Related album")).toBeTruthy();
});

test("changing search cancels the previous model request", async () => {
  renderHomeFeed();
  fireEvent.change(screen.getByLabelText("Search galleries"), {
    target: { value: "маленька дівчинка і квіти" },
  });
  await waitFor(() =>
    expect(listGalleries).toHaveBeenCalledWith(
      1,
      undefined,
      expect.objectContaining({ q: "маленька дівчинка і квіти" }),
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    ),
  );
  const previousSignal = vi.mocked(listGalleries).mock.lastCall?.[3]?.signal;
  fireEvent.change(screen.getByLabelText("Search galleries"), {
    target: { value: "маленька дівчинка" },
  });
  await waitFor(() => expect(previousSignal?.aborted).toBe(true));
});

test("search shows galleries before individual photos", async () => {
  mockFirstPage([album]);
  renderHomeFeed();
  fireEvent.change(screen.getByLabelText("Search galleries"), { target: { value: "dog" } });
  const photos = await screen.findByRole("heading", { name: "Photos (0)" });
  const galleries = screen.getByRole("heading", { name: "Albums" });
  expect(galleries.compareDocumentPosition(photos) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

/** Returns galleries with one matching photo linked to both supplied records. */
function mockMatchingPhotoSearch(collection: GalleryRecord): void {
  const literalResult: Awaited<ReturnType<typeof listGalleries>> = {
    items: [album, collection],
    metadata: { page: 1, size: 20, total_count: 2, total_pages: 1 },
    matchingMedia: {
      items: [
        {
          galleryId: album.id,
          linkedGalleries: [album, collection].map(({ id, name, type, ownerId }) => ({
            id,
            name,
            type,
            ownerId,
          })),
          path: "/NASPool/Photos/dog.jpg",
          mediaType: "IMAGE",
          width: 640,
          height: 480,
          livePhotoPath: null,
          caption: "A dog on a sofa",
          tags: [{ category: "OBJECT", value: "Dog" }],
        },
      ],
      total: 1,
      limit: 50,
      offset: 0,
    },
  };
  vi.mocked(listGalleries).mockImplementation(async (_page, _owner, _filters, options) =>
    options?.searchMode === "semantic"
      ? { items: [], metadata: { page: 1, size: 20, total_count: 0, total_pages: 0 } }
      : literalResult,
  );
}

test.each([
  { scope: "home" as const, expected: [album.id, "00000000-0000-4000-8000-000000000002"] },
  { scope: "shared" as const, expected: ["00000000-0000-4000-8000-000000000002"] },
])("matching photo links follow the $scope gallery scope", async ({ scope, expected }) => {
  const collection = {
    ...album,
    id: "00000000-0000-4000-8000-000000000002",
    name: "City trip",
    type: "COLLECTION" as const,
    ownerId: "bob",
  };
  mockMatchingPhotoSearch(collection);
  render(
    <GalleryFeed
      scope={scope}
      userId="alice"
      workingDir="/home"
      {...defaultSearchFeatureFlags}
      onOpen={vi.fn()}
    />,
  );
  fireEvent.change(screen.getByLabelText("Search galleries"), { target: { value: "dog" } });
  const card = await screen.findByTestId("moments-media-search-card");
  const links = within(card).getAllByRole("link");
  expect(links.map((link) => link.getAttribute("href"))).toEqual(
    expected.map((id) => `/galleries/${id}`),
  );
});

test.each([
  { label: "Type", option: "Collections", filter: { type: "COLLECTION" } },
  { label: "Visibility", option: "Public", filter: { visibility: "PUBLIC" } },
])("$label filter sends the selected value to the backend", async ({ label, option, filter }) => {
  renderHomeFeed();
  fireEvent.mouseDown(screen.getByLabelText(label));
  fireEvent.click(screen.getByRole("option", { name: option }));
  await waitFor(() =>
    expect(listGalleries).toHaveBeenCalledWith(
      1,
      undefined,
      expect.objectContaining(filter),
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    ),
  );
});

test("media filter sends multiple selected types to the backend", async () => {
  renderHomeFeed();
  fireEvent.mouseDown(screen.getByLabelText("Media type"));
  fireEvent.click(screen.getByRole("option", { name: "Photos" }));
  fireEvent.click(screen.getByRole("option", { name: "Videos" }));
  await waitFor(() =>
    expect(listGalleries).toHaveBeenCalledWith(
      1,
      undefined,
      expect.objectContaining({ mediaType: ["IMAGE", "VIDEO"] }),
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    ),
  );
});

test("location filter searches only after selecting a suggested place", async () => {
  renderHomeFeed();
  fireEvent.change(screen.getByLabelText("Location"), { target: { value: "Copen" } });
  expect(vi.mocked(listGalleries).mock.calls.every((call) => !call[2]?.location)).toBe(true);
  fireEvent.click(await screen.findByRole("option", { name: "Copenhagen, Denmark" }));
  await waitFor(() =>
    expect(listGalleries).toHaveBeenCalledWith(
      1,
      undefined,
      expect.objectContaining({ location: "Copenhagen, Denmark" }),
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    ),
  );
});

test("location suggestions load immediately when typing", async () => {
  renderHomeFeed();
  fireEvent.change(screen.getByLabelText("Location"), { target: { value: "Cop" } });
  await waitFor(() =>
    expect(listKnownLocations).toHaveBeenCalledWith("Cop", 0, expect.any(AbortSignal)),
  );
});

test("location suggestions fetch the next page near the end of the list", async () => {
  vi.mocked(listKnownLocations)
    .mockResolvedValueOnce({ items: ["Copenhagen, Denmark"], hasMore: true })
    .mockResolvedValueOnce({ items: ["Drammen, Norway"], hasMore: false });
  renderHomeFeed();
  fireEvent.change(screen.getByLabelText("Location"), { target: { value: "C" } });
  const listbox = await screen.findByRole("listbox");
  await screen.findByRole("option", { name: "Copenhagen, Denmark" });
  Object.defineProperties(listbox, {
    scrollTop: { configurable: true, value: 80 },
    clientHeight: { configurable: true, value: 20 },
    scrollHeight: { configurable: true, value: 100 },
  });
  fireEvent.scroll(listbox);
  await waitFor(() =>
    expect(listKnownLocations).toHaveBeenCalledWith("C", 1, expect.any(AbortSignal)),
  );
});

test("clear filters restores the unfiltered feed", async () => {
  renderHomeFeed();
  fireEvent.mouseDown(screen.getByLabelText("Type"));
  fireEvent.click(screen.getByRole("option", { name: "Albums" }));
  fireEvent.click(screen.getByRole("button", { name: "Clear filters" }));
  await waitFor(() =>
    expect(listGalleries).toHaveBeenLastCalledWith(
      1,
      undefined,
      expect.objectContaining({ type: undefined }),
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    ),
  );
});

test("opening a feed card selects its gallery", async () => {
  mockFirstPage([album]);
  const onOpen = vi.fn();
  renderHomeFeed(onOpen);
  fireEvent.click(await screen.findByText("First album"));
  expect(onOpen).toHaveBeenCalledWith(album);
});

test("ordinary gallery card clicks stay in the SPA", async () => {
  mockFirstPage([album]);
  renderHomeFeed();
  const card = (await screen.findByText("First album")).closest("a");
  if (!card) throw new Error("Gallery card link was not rendered.");
  expect(fireEvent.click(card)).toBe(false);
});

test("an owner can open the editor directly from a gallery card", async () => {
  mockFirstPage([album]);
  renderHomeFeed();
  fireEvent.click(await screen.findByRole("button", { name: "Edit album First album" }));
  expect(screen.getByRole("button", { name: "Save gallery changes" })).toBeTruthy();
});

test("an owned collection card also exposes an edit action", async () => {
  mockFirstPage([
    { ...album, type: "COLLECTION", name: "Family collection", uploadDirectory: null },
  ]);
  renderHomeFeed();
  expect(
    await screen.findByRole("button", { name: "Edit collection Family collection" }),
  ).toBeTruthy();
});

test("saving from the card editor updates the feed card", async () => {
  mockFirstPage([album]);
  renderHomeFeed();
  fireEvent.click(await screen.findByRole("button", { name: "Edit album First album" }));
  fireEvent.click(screen.getByRole("button", { name: "Save gallery changes" }));
  expect(await screen.findByText("Edited album")).toBeTruthy();
});

test("another user's gallery card has no edit action", async () => {
  mockFirstPage([{ ...album, ownerId: "bob" }]);
  renderHomeFeed();
  await screen.findByText("First album");
  expect(screen.queryByRole("button", { name: "Edit album First album" })).toBeNull();
});

test("creating a gallery opens the saved item", async () => {
  const onOpen = vi.fn();
  renderHomeFeed(onOpen);
  fireEvent.click(screen.getByRole("button", { name: "Create album or collection" }));
  fireEvent.click(screen.getByRole("button", { name: "Create gallery" }));
  expect(onOpen).toHaveBeenCalledWith(album);
});

test("cancel closes the gallery creation modal", async () => {
  renderHomeFeed();
  fireEvent.click(screen.getByRole("button", { name: "Create album or collection" }));
  fireEvent.click(screen.getByRole("button", { name: "Cancel creation" }));
  expect(screen.queryByRole("button", { name: "Cancel creation" })).toBeNull();
});
