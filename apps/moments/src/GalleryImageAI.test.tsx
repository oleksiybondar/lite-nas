// @vitest-environment jsdom

import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { GalleryImageAI } from "./GalleryImageAI";
import type { GalleryItem } from "./gallery-model";
import { renderWithLanguage as render } from "./test-utils/language";

const galleryId = "00000000-0000-4000-8000-000000000001";
const scanId = "00000000-0000-4000-8000-000000000002";
const item: GalleryItem = {
  id: "image",
  url: "/f/photos/one%20photo.jpg",
  filename: "one photo.jpg",
  kind: "image",
  caption: "A photo",
};

function mountPhotoActions() {
  const onCaptionUpdated = vi.fn();
  const fetchMock = vi.fn(async () =>
    Response.json({
      id: scanId,
      galleryId,
      status: "COMPLETED",
      totalItems: 1,
      processedItems: 1,
      successfulItems: 1,
      failedItems: 0,
      createdAt: "2026-12-08T15:00:00Z",
      startedAt: null,
      finishedAt: null,
      errorSummary: null,
      metadataStatus: { publishedItems: 1, metadataItems: 1, taggedItems: 0, captionedItems: 1 },
    }),
  );
  vi.stubGlobal("fetch", fetchMock);
  render(
    <GalleryImageAI item={item} options={{ galleryId, onCaptionUpdated, canManage: () => true }} />,
  );
  return { fetchMock, onCaptionUpdated };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test.each([
  ["Regenerate caption", "caption-scans", true],
  ["Translate caption", "translations/translate", false],
])("%s submits only the selected photo", async (label, route, force) => {
  const { fetchMock } = mountPhotoActions();
  fireEvent.click(screen.getByRole("button", { name: label }));
  await waitFor(() =>
    expect(fetchMock).toHaveBeenCalledWith(
      `/api/galleries/${galleryId}/${route}`,
      expect.objectContaining({ body: JSON.stringify({ force, path: "/photos/one photo.jpg" }) }),
    ),
  );
});

test("photo AI refreshes the published caption when its job completes", async () => {
  const { onCaptionUpdated } = mountPhotoActions();
  fireEvent.click(screen.getByRole("button", { name: "Translate caption" }));
  await waitFor(() => expect(onCaptionUpdated).toHaveBeenCalledOnce());
});

test("an AI caption with angle brackets is displayed as literal text", () => {
  const caption = "Olena's <em>photo</em> & the $5 ticket";
  render(
    <GalleryImageAI
      item={{ ...item, caption }}
      options={{ galleryId, onCaptionUpdated: vi.fn(), canManage: () => true }}
    />,
  );
  expect(screen.getByText(caption)).toBeTruthy();
});
