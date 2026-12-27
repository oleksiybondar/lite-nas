// @vitest-environment jsdom

import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { GalleryScanControls } from "./GalleryScanControls";
import {
  getGalleryScanBatch,
  latestGalleryScan,
  latestGalleryScanBatch,
  startGalleryScanBatch,
} from "./moments-data";
import type { GalleryScanBatch } from "./schemas";
import { renderWithLanguage as render } from "./test-utils/language";

vi.mock("./moments-data", () => ({
  cancelGalleryScan: vi.fn(),
  getGalleryScanBatch: vi.fn(),
  latestGalleryScan: vi.fn(),
  latestGalleryScanBatch: vi.fn(),
  startGalleryScanBatch: vi.fn(),
}));

const galleryId = "00000000-0000-4000-8000-000000000001";
const batchId = "00000000-0000-4000-8000-000000000002";
const kinds = ["MEDIA", "CAPTION", "TRANSLATION", "VECTOR"] as const;

/** Creates the batch response for one selected set of scan kinds. */
function batch(selection: {
  media: boolean;
  caption: boolean;
  translation: boolean;
  vector: boolean;
}): GalleryScanBatch {
  return {
    id: batchId,
    galleryId,
    status: "READY",
    steps: kinds
      .filter((kind) => selection[kind.toLowerCase() as keyof typeof selection])
      .map((kind) => ({
        kind,
        force: false,
        status: "PLANNED",
        errorSummary: null,
        job: null,
      })),
  };
}

/** Opens a table whose latest statuses have been loaded. */
async function renderReadyTable(): Promise<void> {
  render(<GalleryScanControls galleryId={galleryId} galleryType="ALBUM" open />);
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "Run selected" }).hasAttribute("disabled")).toBe(
      false,
    ),
  );
}

beforeEach(() => {
  vi.mocked(latestGalleryScan).mockResolvedValue(null);
  vi.mocked(latestGalleryScanBatch).mockResolvedValue(null);
  vi.mocked(startGalleryScanBatch).mockImplementation(async (_id, selection) => batch(selection));
  vi.mocked(getGalleryScanBatch).mockResolvedValue(
    batch({ media: true, caption: true, translation: true, vector: true }),
  );
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

test("table presents batch jobs in submission order", async () => {
  await renderReadyTable();
  expect(
    within(screen.getByRole("table"))
      .getAllByRole("row")
      .slice(1)
      .map(
        (row) =>
          row.textContent?.match(/Media scan|Image captions|Translations|Search vectors/)?.[0],
      ),
  ).toEqual(["Media scan", "Image captions", "Translations", "Search vectors"]);
});

test("collection table excludes album-only scan kinds", async () => {
  render(<GalleryScanControls galleryId={galleryId} galleryType="COLLECTION" open />);
  expect(screen.queryByRole("checkbox", { name: "Select Media scan" })).toBeNull();
});

test("run selected submits one durable batch", async () => {
  await renderReadyTable();
  fireEvent.click(screen.getByRole("button", { name: "Run selected" }));
  await waitFor(() => expect(startGalleryScanBatch).toHaveBeenCalledTimes(1));
});

test("bulk force reaches the caption batch choice", async () => {
  await renderReadyTable();
  fireEvent.click(
    screen.getByRole("switch", { name: "Regenerate existing captions and model translations" }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Run selected" }));
  await waitFor(() =>
    expect(startGalleryScanBatch).toHaveBeenCalledWith(
      galleryId,
      expect.objectContaining({ forceCaption: true }),
    ),
  );
});

test("unchecked captions are absent from the submitted batch", async () => {
  await renderReadyTable();
  fireEvent.click(screen.getByRole("checkbox", { name: "Select Image captions" }));
  fireEvent.click(screen.getByRole("button", { name: "Run selected" }));
  await waitFor(() =>
    expect(startGalleryScanBatch).toHaveBeenCalledWith(
      galleryId,
      expect.objectContaining({ caption: false }),
    ),
  );
});

test("an existing durable batch resumes polling when the dialog opens", async () => {
  vi.mocked(latestGalleryScanBatch).mockResolvedValue(
    batch({ media: true, caption: true, translation: true, vector: true }),
  );
  render(<GalleryScanControls galleryId={galleryId} galleryType="ALBUM" open />);
  await waitFor(() => expect(screen.getAllByText("Pending").length).toBeGreaterThan(0));
});

test("a step rejected before job creation remains visible in the dialog", async () => {
  const rejected = batch({ media: false, caption: true, translation: false, vector: false });
  rejected.status = "PARTIAL";
  rejected.steps[0].status = "FAILED";
  rejected.steps[0].errorSummary = "batch source claim expired";
  vi.mocked(latestGalleryScanBatch).mockResolvedValue(rejected);
  render(<GalleryScanControls galleryId={galleryId} galleryType="ALBUM" open />);
  await waitFor(() => expect(screen.getByText("batch source claim expired")).toBeTruthy());
});
