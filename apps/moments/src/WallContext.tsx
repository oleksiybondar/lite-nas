import type { ReactElement, ReactNode, RefObject } from "react";
import {
  createContext,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useGallery } from "./GalleryContext";
import type { GalleryLayoutMode } from "./GalleryLayout";

const windowCapacity = 60;
type LoadingDirection = "up" | "down" | null;
type WallRange = { start: number; end: number };
type WallAnchor = { id: string; top: number };
type WallControls = {
  wallRef: RefObject<HTMLDivElement>;
  range: WallRange;
  setRange: React.Dispatch<React.SetStateAction<WallRange>>;
  loading: LoadingDirection;
  setLoading: React.Dispatch<React.SetStateAction<LoadingDirection>>;
  previousTop: React.MutableRefObject<number>;
  scrollRequested: React.MutableRefObject<boolean>;
  anchor: React.MutableRefObject<WallAnchor | null>;
};

/** Uses the page scroller when the wall is inside Moments, with a local fallback for reuse. */
const scrollElement = (wall: HTMLDivElement): HTMLElement =>
  wall.closest<HTMLElement>("[data-moments-scroll]") ?? wall;

/** Scroll position and the bounded, contiguous set of mounted gallery items. */
export type WallState = {
  wallRef: RefObject<HTMLDivElement>;
  layout: GalleryLayoutMode;
  batchSize: number;
  delayMs: number;
  start: number;
  end: number;
  loading: LoadingDirection;
  activeVideoId: string | null;
  setActiveVideoId: (id: string | null) => void;
  onScroll: (element: HTMLElement) => void;
};
const WallContext = createContext<WallState | null>(null);

/** Resets the mounted window when a new gallery or layout is displayed. */
const useResetWall = (
  controls: WallControls,
  layout: GalleryLayoutMode,
  items: readonly unknown[],
  batchSize: number,
): void => {
  const previousLayout = useRef(layout);
  const previousItems = useRef(items);
  useEffect(() => {
    if (previousLayout.current === layout && previousItems.current === items) return;
    previousLayout.current = layout;
    previousItems.current = items;
    controls.setRange({ start: 0, end: Math.min(items.length, batchSize) });
    controls.setLoading(null);
    controls.scrollRequested.current = false;
    if (controls.wallRef.current) scrollElement(controls.wallRef.current).scrollTop = 0;
    controls.previousTop.current = 0;
  }, [layout, items, batchSize, controls]);
};

/** Saves the first visible tile before a full mounted window slides. */
const rememberWallAnchor = (
  wall: HTMLDivElement | null,
  anchor: React.MutableRefObject<WallAnchor | null>,
): void => {
  if (!wall) return;
  const firstVisible = Array.from(
    wall.querySelectorAll<HTMLElement>("[data-gallery-item-id]"),
  ).find(
    (tile) => tile.getBoundingClientRect().bottom > scrollElement(wall).getBoundingClientRect().top,
  );
  if (firstVisible)
    anchor.current = {
      id: firstVisible.dataset.galleryItemId ?? "",
      top: firstVisible.getBoundingClientRect().top,
    };
};

/** Adds the requested batch while keeping at most sixty tiles mounted. */
const advanceWallRange = (
  current: WallRange,
  direction: Exclude<LoadingDirection, null>,
  total: number,
  batchSize: number,
): WallRange => {
  if (direction === "down") {
    const end = Math.min(total, current.end + batchSize);
    return { start: Math.max(0, end - windowCapacity), end };
  }
  const start = Math.max(0, current.start - batchSize);
  return { start, end: Math.min(total, start + windowCapacity) };
};

/** Completes one requested batch and clears its pending scroll signal. */
const completeWallBatch = (
  controls: WallControls,
  direction: Exclude<LoadingDirection, null>,
  total: number,
  batchSize: number,
): void => {
  const { range, wallRef, anchor, setRange, setLoading, scrollRequested } = controls;
  if (range.end - range.start >= windowCapacity) rememberWallAnchor(wallRef.current, anchor);
  setRange((current) => advanceWallRange(current, direction, total, batchSize));
  setLoading(null);
  scrollRequested.current = false;
};

/** Applies delayed batches and records the visible tile for scroll restoration. */
const useLoadBatch = (
  controls: WallControls,
  total: number,
  batchSize: number,
  delayMs: number,
): void => {
  const { range, loading, scrollRequested, setLoading } = controls;
  useEffect(() => {
    if (loading === null && range.start === 0 && range.end < Math.min(total, windowCapacity))
      setLoading("down");
  }, [loading, range, total, setLoading]);
  useEffect(() => {
    if (loading === null) return;
    const timer = window.setTimeout(
      () => completeWallBatch(controls, loading, total, batchSize),
      scrollRequested.current ? 0 : delayMs,
    );
    return () => window.clearTimeout(timer);
  }, [batchSize, delayMs, total, loading, controls, scrollRequested]);
};

/** Chooses an available batch at the edge reached by the current scroll. */
const nextScrollBatch = ({
  wall,
  element,
  direction,
  range,
  total,
}: {
  wall: HTMLDivElement;
  element: HTMLElement;
  direction: "up" | "down";
  range: WallRange;
  total: number;
}): LoadingDirection => {
  if (direction === "down" && range.end < total && nearWallEdge(wall, element, "down"))
    return "down";
  if (direction === "up" && range.start > 0 && nearWallEdge(wall, element, "up")) return "up";
  return null;
};

/** Restores the first visible tile after the mounted range changes. */
const useRestoreWallAnchor = (controls: WallControls): void => {
  const { wallRef, anchor, previousTop } = controls;
  useLayoutEffect(() => {
    const wall = wallRef.current;
    const saved = anchor.current;
    anchor.current = null;
    if (!wall || !saved) return;
    const tile = Array.from(wall.querySelectorAll<HTMLElement>("[data-gallery-item-id]")).find(
      (candidate) => candidate.dataset.galleryItemId === saved.id,
    );
    const scroller = scrollElement(wall);
    if (tile) scroller.scrollTop += tile.getBoundingClientRect().top - saved.top;
    previousTop.current = scroller.scrollTop;
  });
};

/** Reports whether the viewport is near a wall edge in either scroll mode. */
const nearWallEdge = (
  wall: HTMLDivElement,
  element: HTMLElement,
  direction: "up" | "down",
): boolean => {
  const runway = Math.max(800, element.clientHeight * 2);
  if (wall === element) {
    return direction === "down"
      ? element.scrollHeight - element.scrollTop - element.clientHeight < runway
      : element.scrollTop < runway;
  }
  return direction === "down"
    ? wall.getBoundingClientRect().bottom - element.getBoundingClientRect().bottom < runway
    : wall.getBoundingClientRect().top - element.getBoundingClientRect().top > -runway;
};

/** Starts a batch when scrolling reaches an available edge. */
const useWallScroll = (controls: WallControls, total: number): ((element: HTMLElement) => void) => {
  const { wallRef, loading, previousTop } = controls;
  const onScroll = (element: HTMLElement): void => {
    const direction = element.scrollTop >= previousTop.current ? "down" : "up";
    previousTop.current = element.scrollTop;
    const wall = wallRef.current;
    if (loading || !wall) return;
    requestScrollBatch(controls, { wall, element, direction, range: controls.range, total });
  };
  useWallScrollListener(wallRef, onScroll);
  return onScroll;
};

/** Marks a viewport-triggered batch for immediate loading. */
const requestScrollBatch = (
  controls: WallControls,
  position: Parameters<typeof nextScrollBatch>[0],
): void => {
  const next = nextScrollBatch(position);
  if (!next) return;
  controls.scrollRequested.current = true;
  controls.setLoading(next);
};

/** Connects the shared page scroller to the current wall range. */
const useWallScrollListener = (
  wallRef: RefObject<HTMLDivElement>,
  onScroll: (element: HTMLElement) => void,
): void => {
  useEffect(() => {
    const scroller = wallRef.current?.closest<HTMLElement>("[data-moments-scroll]");
    if (!scroller) return;
    const handleScroll = (): void => onScroll(scroller);
    scroller.addEventListener("scroll", handleScroll, { passive: true });
    return () => scroller.removeEventListener("scroll", handleScroll);
  });
};

/** Owns the bounded tile window, scroll position, and playback state. */
const useWallState = (layout: GalleryLayoutMode, delayMs: number, batchSize: number): WallState => {
  const { items } = useGallery();
  const wallRef = useRef<HTMLDivElement>(null);
  const [range, setRange] = useState<WallRange>({
    start: 0,
    end: Math.min(items.length, batchSize),
  });
  const [loading, setLoading] = useState<LoadingDirection>(null);
  const [activeVideoId, setActiveVideoId] = useState<string | null>(null);
  const previousTop = useRef(0);
  const scrollRequested = useRef(false);
  const anchor = useRef<WallAnchor | null>(null);
  const controls = useMemo(
    () => ({
      wallRef,
      range,
      setRange,
      loading,
      setLoading,
      previousTop,
      scrollRequested,
      anchor,
    }),
    [range, loading],
  );
  useResetWall(controls, layout, items, batchSize);
  useLoadBatch(controls, items.length, batchSize, delayMs);
  useRestoreWallAnchor(controls);
  const onScroll = useWallScroll(controls, items.length);
  return {
    wallRef,
    layout,
    batchSize,
    delayMs,
    start: range.start,
    end: range.end,
    loading,
    activeVideoId,
    setActiveVideoId,
    onScroll,
  };
};

/** Adds timed batches, then slides the mounted window toward the scroll edge. */
export const WallProvider = ({
  layout,
  delayMs,
  batchSize,
  children,
}: {
  layout: GalleryLayoutMode;
  delayMs: number;
  batchSize: number;
  children: ReactNode;
}): ReactElement => {
  const value = useWallState(layout, delayMs, batchSize);
  return <WallContext.Provider value={value}>{children}</WallContext.Provider>;
};

/** Reads the gallery's mounted range and wall playback state. */
export const useWall = (): WallState => {
  const value = useContext(WallContext);
  if (!value) throw new Error("WallProvider is required");
  return value;
};
