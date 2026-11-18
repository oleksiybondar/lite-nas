// @vitest-environment jsdom

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { GalleryTranslations } from "./GalleryTranslations";
import { listUserTags, loadGalleryTranslations, loadTagTranslations } from "./moments-data";
import { renderWithLanguage as render } from "./test-utils/language";

vi.mock("./moments-data", () => ({
  listUserTags: vi.fn(),
  loadGalleryTranslations: vi.fn(),
  loadTagTranslations: vi.fn(),
  saveGalleryTranslation: vi.fn(),
  saveTagTranslation: vi.fn(),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

test("gallery and tag translation inputs show the target language flag", async () => {
  vi.mocked(loadGalleryTranslations).mockResolvedValue({
    name: "Holiday",
    description: "Coast",
    nameLanguage: "en",
    descriptionLanguage: "en",
    translations: [],
  });
  vi.mocked(listUserTags).mockResolvedValue([
    { id: "00000000-0000-4000-8000-000000000002", value: "Sea" },
  ]);
  vi.mocked(loadTagTranslations).mockResolvedValue({
    value: "Sea",
    sourceLanguage: "en",
    translations: [],
  });
  render(<GalleryTranslations galleryId="00000000-0000-4000-8000-000000000001" open />);
  expect((await screen.findAllByText("🇺🇦")).length).toBe(3);
});
