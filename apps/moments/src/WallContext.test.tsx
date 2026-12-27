// @vitest-environment jsdom

import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { GalleryProvider } from "./GalleryContext";
import { galleryItemsFromPaths } from "./gallery-model";
import { useWall, WallProvider } from "./WallContext";

/** Exposes the mounted indices and the same scroll element used by the wall. */
const WallProbe = (): ReactElement => {
  const { wallRef, start, end, loading, onScroll } = useWall();
  return (
    <div
      ref={wallRef}
      data-testid="scroll-wall"
      onScroll={(event) => onScroll(event.currentTarget)}
    >
      <output data-testid="range">{`${start}:${end}:${loading ?? "idle"}`}</output>
    </div>
  );
};

/** Mounts enough validated gallery paths to exercise both bounded edges. */
const renderWall = (pageScroll = false): HTMLElement => {
  const items = galleryItemsFromPaths(
    Array.from({ length: 100 }, (_, index) => `/f/home/photos/${index}.jpg`),
  );
  render(
    <GalleryProvider items={items}>
      <WallProvider layout="grid" delayMs={100} batchSize={10}>
        {pageScroll ? (
          <div data-moments-scroll data-testid="page-scroll">
            <WallProbe />
          </div>
        ) : (
          <WallProbe />
        )}
      </WallProvider>
    </GalleryProvider>,
  );
  const element = screen.getByTestId("scroll-wall");
  Object.defineProperty(element, "scrollHeight", { configurable: true, value: 2000 });
  Object.defineProperty(element, "clientHeight", { configurable: true, value: 500 });
  return pageScroll ? screen.getByTestId("page-scroll") : element;
};

/** Advances one scheduled batch and flushes its React state updates. */
const advanceBatch = (): void => {
  act(() => {
    vi.advanceTimersByTime(100);
  });
};

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

test("the wall preloads timed batches only up to its mounted capacity", () => {
  vi.useFakeTimers();
  renderWall();
  for (let index = 0; index < 6; index += 1) advanceBatch();
  expect(screen.getByTestId("range").textContent).toBe("0:60:idle");
});

test("scrolling to the bottom replaces the first batch with the next batch", () => {
  vi.useFakeTimers();
  const element = renderWall();
  for (let index = 0; index < 6; index += 1) advanceBatch();
  element.scrollTop = 1200;
  fireEvent.scroll(element);
  advanceBatch();
  expect(screen.getByTestId("range").textContent).toBe("10:70:idle");
});

test("scrolling starts the next batch before the last 400 pixels", () => {
  vi.useFakeTimers();
  const element = renderWall();
  for (let index = 0; index < 6; index += 1) advanceBatch();
  element.scrollTop = 600;
  fireEvent.scroll(element);
  expect(screen.getByTestId("range").textContent).toBe("0:60:down");
});

test("a scroll-triggered batch does not wait for the prefill interval", () => {
  vi.useFakeTimers();
  const element = renderWall();
  for (let index = 0; index < 6; index += 1) advanceBatch();
  element.scrollTop = 600;
  fireEvent.scroll(element);
  act(() => vi.advanceTimersByTime(0));
  expect(screen.getByTestId("range").textContent).toBe("10:70:idle");
});

test("scrolling back to the top prepends the previous batch", () => {
  vi.useFakeTimers();
  const element = renderWall();
  for (let index = 0; index < 6; index += 1) advanceBatch();
  element.scrollTop = 1200;
  fireEvent.scroll(element);
  advanceBatch();
  element.scrollTop = 0;
  fireEvent.scroll(element);
  advanceBatch();
  expect(screen.getByTestId("range").textContent).toBe("0:60:idle");
});

test("page scrolling loads the next wall batch", () => {
  vi.useFakeTimers();
  const main = renderWall(true);
  const wall = screen.getByTestId("scroll-wall");
  Object.defineProperty(wall, "getBoundingClientRect", {
    configurable: true,
    value: () => ({ top: -1200, bottom: 520 }),
  });
  Object.defineProperty(main, "getBoundingClientRect", {
    configurable: true,
    value: () => ({ top: 0, bottom: 500 }),
  });
  for (let index = 0; index < 6; index += 1) advanceBatch();
  main.scrollTop = 1200;
  fireEvent.scroll(main);
  advanceBatch();
  expect(screen.getByTestId("range").textContent).toBe("10:70:idle");
});
