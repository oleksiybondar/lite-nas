import { useLanguage } from "@lite-nas/language";
import Box from "@mui/material/Box";
import Skeleton from "@mui/material/Skeleton";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useEffect } from "react";
import { useCarousel } from "./CarouselContext";
import { useGallery } from "./GalleryContext";
import { GalleryWallItem } from "./GalleryWallItem";
import { useWall } from "./WallContext";

/** Holds the scroll edge while the next timed batch is prepared. */
const LoadingTilesRow = ({ edge }: { edge: "up" | "down" }): ReactElement => (
  <Stack data-testid={`moments-loading-${edge}`} direction="row" gap={1} py={1}>
    {(["first", "second", "third"] as const).map((slot) => (
      <Skeleton key={slot} variant="rectangular" sx={{ flex: 1, height: 180, borderRadius: 1 }} />
    ))}
  </Stack>
);

/** Renders a bounded flow of tiles and a loading row at the active edge. */
export const GalleryWall = (): ReactElement => {
  const { getLabel } = useLanguage();
  const { items, queue } = useGallery();
  const { wallRef, start, end, loading, layout } = useWall();
  const { current, open } = useCarousel();
  useEffect(() => {
    queue.want(current?.kind === "image" ? [current.url] : []);
    queue.retain(current?.kind === "image" ? [current.url] : []);
  }, [current, queue]);
  const visible = items.slice(start, end);
  return (
    <Box data-testid="moments-gallery" sx={{ width: "100%" }}>
      <Stack
        direction={{ xs: "column", sm: "row" }}
        alignItems={{ xs: "start", sm: "center" }}
        justifyContent="space-between"
        gap={2}
        mb={2}
      >
        <Box>
          <Typography variant="h5">{getLabel("moments.gallery.mediaTitle")}</Typography>
          <Typography color="text.secondary" variant="body2">
            {items.length} {getLabel("moments.gallery.mediaItems")}
          </Typography>
        </Box>
      </Stack>
      <Box
        ref={wallRef}
        sx={{
          minHeight: 360,
          borderRadius: 2,
          bgcolor: "action.hover",
        }}
      >
        {loading === "up" && <LoadingTilesRow edge="up" />}
        <Box
          sx={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fill, minmax(min(100%, 210px), 1fr))",
            gap: 1,
            gridAutoRows: 105,
            alignItems: "stretch",
          }}
        >
          {visible.map((item, offset) => (
            <GalleryWallItem
              key={item.id}
              item={item}
              layout={layout}
              index={start + offset}
              onOpen={() => open(start + offset)}
            />
          ))}
        </Box>
        {loading === "down" && <LoadingTilesRow edge="down" />}
      </Box>
    </Box>
  );
};
