import { useLanguage } from "@lite-nas/language";
import InsertDriveFileOutlinedIcon from "@mui/icons-material/InsertDriveFileOutlined";
import VideoFileOutlinedIcon from "@mui/icons-material/VideoFileOutlined";
import Box from "@mui/material/Box";
import ButtonBase from "@mui/material/ButtonBase";
import Skeleton from "@mui/material/Skeleton";
import Stack from "@mui/material/Stack";
import type { ReactElement } from "react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useGallery } from "./GalleryContext";
import type { GalleryItem } from "./gallery-model";
import { useStream } from "./StreamContext";
import { useWall } from "./WallContext";

/** Shows one preview directly and replaces a failed image with a file glyph. */
const PreviewMedia = ({ item }: { item: GalleryItem }): ReactElement => {
  const stream = useStream();
  const [failed, setFailed] = useState(false);
  if (item.kind === "video") return <VideoFileOutlinedIcon />;
  if (item.kind !== "image" || failed || !stream.image(item.url))
    return <InsertDriveFileOutlinedIcon />;
  return (
    <Box
      component="img"
      src={stream.image(item.url) ?? undefined}
      alt=""
      loading="lazy"
      decoding="async"
      onError={() => setFailed(true)}
      sx={{ width: "100%", height: "100%", objectFit: "cover" }}
    />
  );
};

type PreviewRange = { start: number; end: number };
type PreviewPosition = { selected: number; total: number; batchSize: number; capacity: number };
type PreviewTiming = PreviewPosition & { delayMs: number };

/** Starts with the selected item inside the first configured batch. */
const initialPreviewRange = (
  selected: number,
  total: number,
  batchSize: number,
  capacity: number,
): PreviewRange => {
  return { start: selected, end: Math.min(total, selected + batchSize + 1, selected + capacity) };
};

/** Expands the mounted range without replacing any existing preview elements. */
const growPreviewRange = (
  current: PreviewRange,
  total: number,
  batchSize: number,
  capacity: number,
): PreviewRange => {
  const size = Math.min(capacity, current.end - current.start + batchSize);
  const end = Math.min(total, current.end + batchSize, current.start + size);
  const start = end - size;
  return { start, end };
};

/** Slides a full or growing range only when navigation reaches its edge. */
const shiftPreviewRange = (current: PreviewRange, position: PreviewPosition): PreviewRange => {
  const { selected, total, batchSize, capacity } = position;
  const size = current.end - current.start;
  const atCapacity = size >= capacity;
  const step = atCapacity ? batchSize : Math.max(1, Math.floor(size / 2));
  if (shouldShiftRight(current, selected, total, atCapacity)) {
    const start = Math.min(
      selected,
      total - size,
      Math.max(current.start + step, selected - size + 1),
    );
    return { start, end: start + size };
  }
  if (shouldShiftLeft(current, selected, atCapacity)) {
    const start = Math.max(0, Math.min(current.start - step, selected));
    return { start, end: start + size };
  }
  return current;
};

/** Reports whether the selected preview has reached the right edge. */
const shouldShiftRight = (
  current: PreviewRange,
  selected: number,
  total: number,
  full: boolean,
): boolean =>
  current.end < total && (selected >= current.end || (full && selected >= current.end - 2));

/** Reports whether the selected preview has reached the left edge. */
const shouldShiftLeft = (current: PreviewRange, selected: number, full: boolean): boolean =>
  current.start > 0 && (selected < current.start || (full && selected <= current.start + 1));

/** Advances and centers the mounted preview range as navigation changes. */
const usePreviewRange = ({
  selected,
  total,
  batchSize,
  capacity,
  delayMs,
}: PreviewTiming): PreviewRange => {
  const [range, setRange] = useState(() =>
    initialPreviewRange(selected, total, batchSize, capacity),
  );
  useEffect(() => {
    if (range.end - range.start >= capacity) return;
    const timer = window.setTimeout(
      () => setRange((current) => growPreviewRange(current, total, batchSize, capacity)),
      delayMs,
    );
    return () => window.clearTimeout(timer);
  }, [batchSize, capacity, delayMs, total, range]);
  useEffect(() => {
    setRange((current) => shiftPreviewRange(current, { selected, total, batchSize, capacity }));
  }, [batchSize, capacity, total, selected]);
  return range;
};

/** Renders one selectable thumbnail with its accessible filename. */
const PreviewButton = ({
  item,
  index,
  selected,
  navigate,
  selectedRef,
}: {
  item: GalleryItem;
  index: number;
  selected: number;
  navigate: (step: number) => void;
  selectedRef: React.RefObject<HTMLButtonElement>;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <ButtonBase
      ref={index === selected ? selectedRef : undefined}
      onClick={() => navigate(index - selected)}
      aria-label={getLabel("moments.viewer.show").replace("{filename}", item.filename)}
      aria-pressed={selected === index}
      sx={{
        width: 76,
        height: 58,
        flex: "0 0 auto",
        overflow: "hidden",
        borderRadius: 1,
        border: selected === index ? "2px solid #90caf9" : "2px solid transparent",
        bgcolor: "rgba(255,255,255,0.1)",
        color: "white",
      }}
    >
      <PreviewMedia item={item} />
    </ButtonBase>
  );
};

/** Marks the unloaded side of a preview strip while a timed batch grows. */
const PreviewLoading = ({ side }: { side: "left" | "right" }): ReactElement => (
  <Skeleton
    data-testid={`moments-preview-loading-${side}`}
    variant="rectangular"
    sx={{ width: 76, height: 58, flex: "0 0 auto" }}
  />
);

/** Centers the active preview when the mounted range changes. */
const useCenterPreview = (
  stripRef: React.RefObject<HTMLDivElement>,
  selectedRef: React.RefObject<HTMLButtonElement>,
): void => {
  useLayoutEffect(() => {
    const strip = stripRef.current;
    const preview = selectedRef.current;
    if (!strip || !preview || typeof strip.scrollTo !== "function") return;
    const stripRect = strip.getBoundingClientRect();
    const previewRect = preview.getBoundingClientRect();
    strip.scrollTo({
      left:
        strip.scrollLeft +
        previewRect.left -
        stripRect.left +
        previewRect.width / 2 -
        stripRect.width / 2,
      behavior: "auto",
    });
  });
};

/** Reveals nearby carousel previews in configured batches around the active item. */
export const GalleryPreviewStrip = ({
  selected,
  navigate,
}: {
  selected: number;
  navigate: (step: number) => void;
}): ReactElement => {
  const { items, carouselMaxPreviews, carouselPreloadCount } = useGallery();
  const { delayMs } = useWall();
  const batchSize = carouselPreloadCount;
  const stripRef = useRef<HTMLDivElement>(null);
  const selectedRef = useRef<HTMLButtonElement>(null);
  const capacity = Math.min(items.length, carouselMaxPreviews);
  const range = usePreviewRange({ selected, total: items.length, batchSize, capacity, delayMs });
  useCenterPreview(stripRef, selectedRef);
  return (
    <Stack
      ref={stripRef}
      direction="row"
      gap={1}
      sx={{
        flex: "1 1 0%",
        minWidth: 0,
        maxWidth: "calc(100% - 112px)",
        overflowX: "auto",
        mx: "auto",
        "&::before, &::after": { content: '""', flex: "0 0 calc(50% - 38px)" },
      }}
    >
      {range.end - range.start < capacity && range.start > 0 && <PreviewLoading side="left" />}
      {items.slice(range.start, range.end).map((item, offset) => {
        const index = range.start + offset;
        return (
          <PreviewButton
            key={item.id}
            item={item}
            index={index}
            selected={selected}
            navigate={navigate}
            selectedRef={selectedRef}
          />
        );
      })}
      {range.end - range.start < capacity && range.end < items.length && (
        <PreviewLoading side="right" />
      )}
    </Stack>
  );
};
