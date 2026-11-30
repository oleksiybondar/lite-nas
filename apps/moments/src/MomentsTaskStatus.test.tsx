// @vitest-environment jsdom

import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { MomentsTaskStatus } from "./MomentsTaskStatus";
import { listActiveGalleryScans } from "./moments-data";
import { renderWithLanguage as render } from "./test-utils/language";

vi.mock("./moments-data", () => ({ listActiveGalleryScans: vi.fn() }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

/** Supplies one active scan for the task button and tooltip tests. */
function mockActiveScan(): void {
  vi.mocked(listActiveGalleryScans).mockResolvedValue([
    {
      galleryName: "Photos",
      scan: {
        id: "00000000-0000-4000-8000-000000000001",
        galleryId: "00000000-0000-4000-8000-000000000002",
        kind: "MEDIA",
        status: "RUNNING",
        totalItems: 10,
        processedItems: 4,
        successfulItems: 4,
        failedItems: 0,
        createdAt: "2026-10-26T00:00:00Z",
        startedAt: "2026-10-26T00:00:00Z",
        finishedAt: null,
        errorSummary: null,
        metadataStatus: { publishedItems: 10, metadataItems: 10, taggedItems: 9 },
      },
    },
  ]);
}

test("header icon opens active album scan progress", async () => {
  mockActiveScan();
  render(<MomentsTaskStatus />);
  fireEvent.click(await screen.findByRole("button", { name: "Photos: Media scan 4/10" }));
  expect(await screen.findByText(/Running · 4 \/ 10 processed/)).toBeTruthy();
});

test("header icon tooltip shows active album scan progress", async () => {
  mockActiveScan();
  render(<MomentsTaskStatus />);
  fireEvent.mouseOver(await screen.findByRole("button", { name: "Photos: Media scan 4/10" }));
  expect(await screen.findByRole("tooltip", { name: "Photos: Media scan 4/10" })).toBeTruthy();
});
