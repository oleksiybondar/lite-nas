// biome-ignore-all lint/complexity/noExcessiveLinesPerFunction: each wall item owns its focus and hover lifecycle.
// biome-ignore-all lint/complexity/noExcessiveCognitiveComplexity: still and video fallback share one tile's controls.

import { useLanguage } from "@lite-nas/language";
import OpenInFullIcon from "@mui/icons-material/OpenInFull";
import Box from "@mui/material/Box";
import IconButton from "@mui/material/IconButton";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import type { ReactElement, ReactNode } from "react";
import { useState } from "react";
import { GalleryItemMenu } from "./GalleryItemMenu";
import type { GalleryLayoutMode } from "./GalleryLayout";
import { GalleryPhotoTile } from "./GalleryPhotoTile";
import { GalleryWallMedia } from "./GalleryWallMedia";
import type { GalleryItem } from "./gallery-model";

/** Owns one wall item's geometry, hover/focus lifecycle, and optional action area. */
export const GalleryWallItem = ({
  item,
  onOpen,
  layout,
  index,
  hoverActions,
}: {
  item: GalleryItem;
  onOpen: () => void;
  layout: GalleryLayoutMode;
  index: number;
  hoverActions?: ReactNode;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const interested = hovered || focused;
  let rowSpan = 2;
  if (layout === "masonry" && index % 3 === 1) rowSpan = 3;
  if (layout === "mosaic" && index % 11 === 0) rowSpan = 4;
  if (layout === "justified" && index % 5 === 0) rowSpan = 3;
  return (
    <Box
      data-gallery-item-id={item.id}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
      onFocusCapture={() => setFocused(true)}
      onBlurCapture={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) setFocused(false);
      }}
      sx={{
        position: "relative",
        minWidth: 0,
        height: "100%",
        gridRow: `span ${rowSpan}`,
        borderRadius: 1,
        overflow: "hidden",
        bgcolor: "background.paper",
        "&:hover .gallery-wall-hover, &:focus-within .gallery-wall-hover": {
          opacity: 1,
          transform: "translateY(0)",
        },
      }}
    >
      {item.kind === "image" && (
        <GalleryPhotoTile item={item} onOpen={onOpen} interested={interested} />
      )}
      {item.kind === "video" && <GalleryWallMedia item={item} />}
      {item.kind === "unsupported" && (
        <Box
          component="button"
          type="button"
          aria-label={`${getLabel("moments.gallery.openFile")} ${item.filename}`}
          onClick={onOpen}
          sx={{
            width: "100%",
            height: "100%",
            p: 0,
            border: 0,
            cursor: "pointer",
            bgcolor: "background.paper",
            color: "text.primary",
            "&:focus-visible": {
              outline: "3px solid",
              outlineColor: "primary.main",
              outlineOffset: -3,
            },
          }}
        >
          <Typography variant="body2" textAlign="center" noWrap sx={{ px: 1 }}>
            {getLabel("moments.gallery.unsupportedPreview")}
          </Typography>
        </Box>
      )}
      <Stack
        className="gallery-wall-hover"
        direction="row"
        gap={0.5}
        sx={{
          position: "absolute",
          top: 4,
          right: 4,
          zIndex: 1,
          opacity: 0,
          transform: "translateY(-8px)",
          transition: "opacity 180ms ease, transform 180ms ease",
          "@media (hover: none), (prefers-reduced-motion: reduce)": {
            opacity: 1,
            transform: "none",
            transition: "none",
          },
        }}
      >
        {item.kind === "video" && (
          <IconButton
            onClick={onOpen}
            size="small"
            aria-label={`${getLabel("moments.viewer.openInViewer")} ${item.filename}`}
            sx={{
              color: "common.white",
              bgcolor: "rgba(0,0,0,0.55)",
              "&:hover": { bgcolor: "rgba(0,0,0,0.8)" },
            }}
          >
            <OpenInFullIcon fontSize="small" />
          </IconButton>
        )}
        {hoverActions}
        <GalleryItemMenu item={item} wall />
      </Stack>
    </Box>
  );
};
