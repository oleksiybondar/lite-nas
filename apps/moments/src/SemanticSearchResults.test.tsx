// @vitest-environment jsdom

import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { listGalleries } from "./moments-data";
import { SemanticSearchResults } from "./SemanticSearchResults";
import type { GalleryRecord, MatchingMedia } from "./schemas";
import { renderWithLanguage as render } from "./test-utils/language";

vi.mock("./moments-data", () => ({ listGalleries: vi.fn() }));
vi.mock("./GalleryFeedCard", () => ({
  GalleryFeedCard: ({ gallery }: { gallery: GalleryRecord }) => <div>{gallery.name}</div>,
}));
vi.mock("./GallerySearchMediaCard", () => ({
  GallerySearchMediaCard: ({ item }: { item: MatchingMedia }) => <div>{item.caption}</div>,
}));

const gallery: GalleryRecord = {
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
const photo: MatchingMedia = {
  galleryId: gallery.id,
  linkedGalleries: [
    { id: gallery.id, name: gallery.name, type: gallery.type, ownerId: gallery.ownerId },
  ],
  path: "/NASPool/Photos/one.jpg",
  mediaType: "IMAGE",
  width: 640,
  height: 480,
  livePhotoPath: null,
  caption: "First photo",
  tags: [],
};
const props = {
  query: "dog",
  userId: "alice",
  scope: "home" as const,
  kind: "" as const,
  visibility: "" as const,
  mediaTypes: [],
  location: "",
  onOpen: vi.fn(),
  onEdit: vi.fn(),
  onDeleted: vi.fn(),
};

/** Returns independently pageable semantic album and photo results. */
function pageResult(page: number, offset: number): Awaited<ReturnType<typeof listGalleries>> {
  return {
    items: [{ ...gallery, id: `${gallery.id}-${page}`, name: `Album ${page}` }],
    metadata: { page, size: 50, total_count: 2, total_pages: 2 },
    matchingMedia: {
      items: [{ ...photo, path: `/photo-${offset}.jpg`, caption: `Photo ${offset}` }],
      total: 2,
      limit: 50,
      offset,
    },
  };
}

afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

test("semantic gallery and photo pages append independently", async () => {
  vi.mocked(listGalleries).mockImplementation(async (page, _owner, _filters, options) => {
    const result = pageResult(page, options?.mediaOffset ?? 0);
    if (options?.resultCategory === "photo") return { ...result, items: [] };
    if (options?.resultCategory === "gallery") return { ...result, matchingMedia: undefined };
    return result;
  });
  render(<SemanticSearchResults {...props} />);
  await screen.findByText("Photo 0");
  fireEvent.click(screen.getByRole("button", { name: "Load more galleries" }));
  await screen.findByText("Album 2");
  fireEvent.click(screen.getByRole("button", { name: "Load more photos" }));
  await screen.findByText("Photo 1");
  expect(screen.getByText("Album 2")).toBeTruthy();
});

test("changing search cancels a pending semantic page", async () => {
  vi.mocked(listGalleries)
    .mockResolvedValueOnce(pageResult(1, 0))
    .mockImplementation(() => new Promise(() => undefined));
  const view = render(<SemanticSearchResults {...props} />);
  await screen.findByText("Album 1");
  fireEvent.click(screen.getByRole("button", { name: "Load more galleries" }));
  const pendingSignal = vi.mocked(listGalleries).mock.lastCall?.[3]?.signal;
  view.rerender(<SemanticSearchResults {...props} query="cat" />);
  await waitFor(() => expect(pendingSignal?.aborted).toBe(true));
});
