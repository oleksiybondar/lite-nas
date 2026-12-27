// @vitest-environment jsdom

import { act, cleanup, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { GalleryProvider } from "./GalleryContext";
import { GalleryPreviewStrip } from "./GalleryPreviewStrip";
import { galleryItemsFromPaths } from "./gallery-model";
import { StreamProvider } from "./StreamContext";
import { renderWithLanguage as render } from "./test-utils/language";
import { WallProvider } from "./WallContext";

/** Mounts enough items to verify the carousel's configured pacing and capacity. */
const renderStrip = (
  initialSelected = 50,
  maxPreviews = 60,
  preloadCount = 3,
): { rerenderSelected: (selected: number) => void } => {
  const items = galleryItemsFromPaths(
    Array.from({ length: 100 }, (_, index) => `/f/home/photos/${index}.jpg`),
  );
  const view = (selected: number) => (
    <StreamProvider>
      <GalleryProvider
        items={items}
        carouselMaxPreviews={maxPreviews}
        carouselPreloadCount={preloadCount}
      >
        <WallProvider layout="grid" batchSize={10} delayMs={500}>
          <GalleryPreviewStrip selected={selected} navigate={vi.fn()} />
        </WallProvider>
      </GalleryProvider>
    </StreamProvider>
  );
  const result = render(view(initialSelected));
  return { rerenderSelected: (selected) => result.rerender(view(selected)) };
};

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

test("the selected carousel preview appears in the first batch", () => {
  vi.useFakeTimers();
  renderStrip();
  expect(screen.getByRole("button", { name: "Show 50.jpg" }).getAttribute("aria-pressed")).toBe(
    "true",
  );
});

test("the carousel adds three next previews after 500 milliseconds", () => {
  vi.useFakeTimers();
  renderStrip();
  act(() => {
    vi.advanceTimersByTime(500);
  });
  expect(screen.getAllByRole("button")).toHaveLength(7);
});

test("the carousel stops mounting previews at sixty", () => {
  vi.useFakeTimers();
  renderStrip();
  for (let index = 0; index < 19; index += 1)
    act(() => {
      vi.advanceTimersByTime(500);
    });
  expect(screen.getAllByRole("button")).toHaveLength(60);
});

test("nearby carousel navigation retains an existing preview element", () => {
  vi.useFakeTimers();
  const { rerenderSelected } = renderStrip();
  const image = screen.getByRole("button", { name: "Show 50.jpg" }).querySelector("img");
  rerenderSelected(51);
  expect(screen.getByRole("button", { name: "Show 50.jpg" }).querySelector("img")).toBe(image);
});

test("sliding the full carousel window retains previews in its overlap", () => {
  vi.useFakeTimers();
  const { rerenderSelected } = renderStrip(20);
  for (let index = 0; index < 19; index += 1)
    act(() => {
      vi.advanceTimersByTime(500);
    });
  const image = screen.getByRole("button", { name: "Show 50.jpg" }).querySelector("img");
  rerenderSelected(79);
  expect(screen.getByRole("button", { name: "Show 50.jpg" }).querySelector("img")).toBe(image);
});

test("sliding back up retains previews in the bounded window", () => {
  vi.useFakeTimers();
  const { rerenderSelected } = renderStrip(20);
  for (let index = 0; index < 19; index += 1)
    act(() => {
      vi.advanceTimersByTime(500);
    });
  rerenderSelected(79);
  const image = screen.getByRole("button", { name: "Show 50.jpg" }).querySelector("img");
  rerenderSelected(23);
  expect(screen.getByRole("button", { name: "Show 50.jpg" }).querySelector("img")).toBe(image);
});

test("the full carousel window shifts forward by one batch at its edge", () => {
  vi.useFakeTimers();
  const { rerenderSelected } = renderStrip(20);
  for (let index = 0; index < 19; index += 1)
    act(() => {
      vi.advanceTimersByTime(500);
    });
  rerenderSelected(79);
  expect(screen.getByRole("button", { name: "Show 82.jpg" })).toBeTruthy();
});

test("the full carousel window shifts backward by one batch at its edge", () => {
  vi.useFakeTimers();
  const { rerenderSelected } = renderStrip(20);
  for (let index = 0; index < 19; index += 1)
    act(() => {
      vi.advanceTimersByTime(500);
    });
  rerenderSelected(79);
  rerenderSelected(23);
  expect(screen.getByRole("button", { name: "Show 20.jpg" })).toBeTruthy();
});

test("the first carousel batch contains exactly the next three previews", () => {
  vi.useFakeTimers();
  renderStrip();
  expect(screen.getAllByRole("button")).toHaveLength(4);
});

test("a smaller configured carousel cap limits mounted previews", () => {
  vi.useFakeTimers();
  renderStrip(20, 12, 3);
  for (let index = 0; index < 4; index += 1)
    act(() => {
      vi.advanceTimersByTime(500);
    });
  expect(screen.getAllByRole("button")).toHaveLength(12);
});

test("the first carousel batch starts with the selected item", () => {
  vi.useFakeTimers();
  renderStrip();
  expect(screen.queryByRole("button", { name: "Show 49.jpg" })).toBeNull();
});

test("a small carousel cap keeps the selected preview mounted when sliding", () => {
  vi.useFakeTimers();
  const { rerenderSelected } = renderStrip(50, 4, 3);
  rerenderSelected(52);
  expect(screen.getByRole("button", { name: "Show 52.jpg" }).getAttribute("aria-pressed")).toBe(
    "true",
  );
});
