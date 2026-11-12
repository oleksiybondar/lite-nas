// @vitest-environment jsdom

import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { GalleryDeleteButton } from "./GalleryDeleteButton";
import { GalleryFeedCard } from "./GalleryFeedCard";
import { deleteGallery } from "./moments-data";
import type { GalleryRecord } from "./schemas";
import { renderWithLanguage as render } from "./test-utils/language";

vi.mock("./moments-data", () => ({
  deleteGallery: vi.fn(),
  galleryFiles: vi.fn().mockResolvedValue([]),
}));

const album: GalleryRecord = {
  id: "00000000-0000-4000-8000-000000000001",
  type: "ALBUM",
  name: "Photos",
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

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

test("owner confirms deletion of album metadata", async () => {
  vi.mocked(deleteGallery).mockResolvedValue(undefined);
  const onDeleted = vi.fn();
  render(<GalleryDeleteButton gallery={album} onDeleted={onDeleted} />);
  fireEvent.click(screen.getByRole("button", { name: "Delete album Photos" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Type yes to confirm" }), {
    target: { value: "yes" },
  });
  fireEvent.click(screen.getByTestId("confirm-action-submit"));
  await waitFor(() => expect(onDeleted).toHaveBeenCalledWith(album.id));
});

test("shared album does not offer deletion to another user", () => {
  render(
    <GalleryFeedCard
      gallery={album}
      userId="bob"
      onOpen={vi.fn()}
      onEdit={vi.fn()}
      onDeleted={vi.fn()}
    />,
  );
  expect(screen.queryByRole("button", { name: "Delete album Photos" })).toBeNull();
});
