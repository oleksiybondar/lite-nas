// @vitest-environment jsdom

import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { loadSearchCalibration, saveSearchCalibration } from "./api";
import { listGalleries } from "./moments-data";
import { SearchCalibration } from "./SearchCalibration";
import { renderWithLanguage as render } from "./test-utils/language";

vi.mock("./api", () => ({
  loadSearchCalibration: vi.fn(),
  saveSearchCalibration: vi.fn(),
}));
vi.mock("./moments-data", () => ({ listGalleries: vi.fn() }));

afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

test("calibration previews the threshold without saving it", async () => {
  vi.mocked(loadSearchCalibration).mockResolvedValue({
    model: "e5",
    threshold: 0.75,
    calibrated: false,
  });
  vi.mocked(listGalleries).mockResolvedValue({
    items: [],
    metadata: { page: 1, size: 50, total_count: 0, total_pages: 0 },
  });
  render(<SearchCalibration />);
  await screen.findByText(/default threshold is provisional/);
  fireEvent.change(screen.getByLabelText("Preview search"), { target: { value: "кіт" } });
  fireEvent.click(screen.getByRole("button", { name: "Preview" }));
  await waitFor(() =>
    expect(listGalleries).toHaveBeenCalledWith(
      1,
      undefined,
      { q: "кіт" },
      expect.objectContaining({ searchThreshold: 0.75, includeLiteral: true }),
    ),
  );
  expect(saveSearchCalibration).not.toHaveBeenCalled();
});

test("calibration saves the shared threshold", async () => {
  vi.mocked(loadSearchCalibration).mockResolvedValue({
    model: "e5",
    threshold: 0.75,
    calibrated: false,
  });
  vi.mocked(saveSearchCalibration).mockResolvedValue({
    model: "e5",
    threshold: 0.75,
    calibrated: true,
  });
  render(<SearchCalibration />);
  await screen.findByText(/default threshold is provisional/);
  fireEvent.click(screen.getByRole("button", { name: "Save threshold" }));
  await waitFor(() => expect(saveSearchCalibration).toHaveBeenCalledWith(0.75));
});
