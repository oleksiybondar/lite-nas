import { useLanguage } from "@lite-nas/language";
import Box from "@mui/material/Box";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useState } from "react";
import { GalleryVideoTile } from "./GalleryVideoTile";
import type { GalleryItem } from "./gallery-model";
import { useStream } from "./StreamContext";

/** Owns a wall media element's failure and replaces it with a local fallback. */
export const GalleryWallMedia = ({
  item,
  onFailure,
}: {
  item: GalleryItem;
  onFailure?: () => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const stream = useStream();
  const [failed, setFailed] = useState(false);
  if (item.kind === "video") return <GalleryVideoTile item={item} />;
  if (failed || !stream.image(item.url))
    return <Typography sx={{ p: 2 }}>{getLabel("moments.gallery.imageUnavailable")}</Typography>;
  return (
    <Box
      component="img"
      src={stream.image(item.url) ?? undefined}
      alt={item.filename}
      loading="lazy"
      decoding="async"
      onError={() => {
        setFailed(true);
        onFailure?.();
      }}
      sx={{ position: "absolute", inset: 0, width: "100%", height: "100%", objectFit: "cover" }}
    />
  );
};
