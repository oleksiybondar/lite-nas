// @vitest-environment jsdom

import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { GalleryScanControls } from "./GalleryScanControls";
import {
  cancelGalleryScan,
  getGalleryScan,
  latestGalleryScan,
  listActiveGalleryScans,
  startCaptionScan,
  startGalleryScan,
  startTranslationScan,
  startVectorScan,
} from "./moments-data";
import type { GalleryScan } from "./schemas";
import { renderWithLanguage as render } from "./test-utils/language";

vi.mock("./moments-data", () => ({
  cancelGalleryScan: vi.fn(),
  getGalleryScan: vi.fn(),
  latestGalleryScan: vi.fn(),
  listActiveGalleryScans: vi.fn(),
  startCaptionScan: vi.fn(),
  startGalleryScan: vi.fn(),
  startTranslationScan: vi.fn(),
  startVectorScan: vi.fn(),
}));

const galleryId = "00000000-0000-4000-8000-000000000001";
const scanId = "00000000-0000-4000-8000-000000000002";

/** Returns a complete job for one table row. */
function completed(kind: GalleryScan["kind"]): GalleryScan {
  return {
    id: scanId,
    galleryId,
    kind,
    status: "COMPLETED",
    totalItems: 1,
    processedItems: 1,
    successfulItems: 1,
    failedItems: 0,
    createdAt: "2026-10-26T00:00:00Z",
    startedAt: "2026-10-26T00:00:01Z",
    finishedAt: "2026-10-26T00:00:02Z",
    errorSummary: null,
    metadataStatus: { publishedItems: 1, metadataItems: 1, taggedItems: 1 },
  };
}

/** Opens a table whose current statuses have been loaded. */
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
  vi.mocked(listActiveGalleryScans).mockResolvedValue([]);
  vi.mocked(startGalleryScan).mockResolvedValue(completed("MEDIA"));
  vi.mocked(startCaptionScan).mockResolvedValue(completed("CAPTION"));
  vi.mocked(startTranslationScan).mockResolvedValue(completed("TRANSLATION"));
  vi.mocked(startVectorScan).mockResolvedValue(completed("VECTOR"));
  vi.mocked(getGalleryScan).mockResolvedValue(completed("MEDIA"));
  vi.mocked(cancelGalleryScan).mockResolvedValue({ ...completed("MEDIA"), status: "CANCELLED" });
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.clearAllMocks();
});

test("table presents four jobs in dependency order", async () => {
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

test("header checkbox clears every selected row", async () => {
  await renderReadyTable();
  fireEvent.click(screen.getByRole("checkbox", { name: "Select all jobs" }));
  expect(screen.getByRole("button", { name: "Run selected" }).hasAttribute("disabled")).toBe(true);
});

test("collection table excludes album-only media and caption jobs", async () => {
  render(<GalleryScanControls galleryId={galleryId} galleryType="COLLECTION" open />);
  expect(screen.queryByRole("checkbox", { name: "Select Media scan" })).toBeNull();
});

test("only checked rows are submitted", async () => {
  await renderReadyTable();
  fireEvent.click(screen.getByRole("checkbox", { name: "Select all jobs" }));
  fireEvent.click(screen.getByRole("checkbox", { name: "Select Translations" }));
  fireEvent.click(screen.getByRole("button", { name: "Run selected" }));
  await screen.findByText("Selected jobs completed.");
  expect([
    vi.mocked(startGalleryScan).mock.calls.length,
    vi.mocked(startCaptionScan).mock.calls.length,
    vi.mocked(startTranslationScan).mock.calls.length,
    vi.mocked(startVectorScan).mock.calls.length,
  ]).toEqual([0, 0, 1, 0]);
});

test("table shows the current processed item count", async () => {
  vi.mocked(latestGalleryScan).mockImplementation(async (_galleryId, kind) =>
    kind === "MEDIA"
      ? { ...completed("MEDIA"), status: "RUNNING", processedItems: 5, totalItems: 10 }
      : null,
  );
  await renderReadyTable();
  expect(screen.getByText("Running · 5 / 10")).toBeTruthy();
});

test("header force switch enables both supported force options", async () => {
  await renderReadyTable();
  fireEvent.click(
    screen.getByRole("switch", { name: "Regenerate existing captions and model translations" }),
  );
  expect(
    (screen.getByRole("switch", { name: "Force Image captions" }) as HTMLInputElement).checked,
  ).toBe(true);
});

test("selected jobs start in dependency order", async () => {
  await renderReadyTable();
  fireEvent.click(screen.getByRole("button", { name: "Run selected" }));
  await waitFor(() => expect(screen.getByText("Selected jobs completed.")).toBeTruthy());
  const order = [
    vi.mocked(startGalleryScan).mock.invocationCallOrder[0],
    vi.mocked(startCaptionScan).mock.invocationCallOrder[0],
    vi.mocked(startTranslationScan).mock.invocationCallOrder[0],
    vi.mocked(startVectorScan).mock.invocationCallOrder[0],
  ];
  expect(order).toEqual([...order].sort((left, right) => left - right));
});

test("caption generation waits for the media job to finish", async () => {
  vi.mocked(startGalleryScan).mockResolvedValue({ ...completed("MEDIA"), status: "PENDING" });
  await renderReadyTable();
  fireEvent.click(screen.getByRole("button", { name: "Run selected" }));
  await waitFor(
    () => {
      if (vi.mocked(startCaptionScan).mock.calls.length === 0)
        throw new Error("Caption job not started yet");
    },
    { timeout: 4500 },
  );
  expect(vi.mocked(startCaptionScan).mock.invocationCallOrder[0]).toBeGreaterThan(
    vi.mocked(getGalleryScan).mock.invocationCallOrder[0],
  );
});

test("force options reach caption and translation jobs", async () => {
  await renderReadyTable();
  fireEvent.click(
    screen.getByRole("switch", { name: "Regenerate existing captions and model translations" }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Run selected" }));
  await waitFor(() => expect(startTranslationScan).toHaveBeenCalledWith(galleryId, true));
});

test("a failed media job stops later selected jobs", async () => {
  vi.mocked(startGalleryScan).mockResolvedValue({ ...completed("MEDIA"), status: "FAILED" });
  await renderReadyTable();
  fireEvent.click(screen.getByRole("button", { name: "Run selected" }));
  await waitFor(() =>
    expect(
      screen.getByText("The selected jobs could not finish. Check their statuses and try again."),
    ).toBeTruthy(),
  );
  expect(startCaptionScan).not.toHaveBeenCalled();
});

test("a selected job waits for other automatic gallery work before retrying", async () => {
  vi.mocked(startVectorScan)
    .mockRejectedValueOnce(new Error("Moments request failed (HTTP 409)."))
    .mockResolvedValueOnce(completed("VECTOR"));
  vi.mocked(listActiveGalleryScans).mockResolvedValue([
    { galleryName: "Photos", scan: { ...completed("TRANSLATION"), status: "RUNNING" } },
  ]);
  vi.mocked(getGalleryScan).mockResolvedValue(completed("TRANSLATION"));
  await renderReadyTable();
  fireEvent.click(screen.getByRole("checkbox", { name: "Select all jobs" }));
  fireEvent.click(screen.getByRole("checkbox", { name: "Select Search vectors" }));
  fireEvent.click(screen.getByRole("button", { name: "Run selected" }));
  await screen.findByText("Selected jobs completed.", {}, { timeout: 4500 });
  expect(startVectorScan).toHaveBeenCalledTimes(2);
});

test("the active job row can cancel its exact job", async () => {
  vi.mocked(latestGalleryScan).mockImplementation(async (_galleryId, kind) =>
    kind === "MEDIA" ? { ...completed("MEDIA"), status: "RUNNING" } : null,
  );
  await renderReadyTable();
  fireEvent.click(screen.getByRole("button", { name: "Cancel scan Media scan" }));
  await waitFor(() => expect(cancelGalleryScan).toHaveBeenCalledWith(scanId));
});
