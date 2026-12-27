// biome-ignore-all lint/complexity/noExcessiveCognitiveComplexity: image state and EXIF overlays compose one wall tile.
// biome-ignore-all lint/complexity/noExcessiveLinesPerFunction: image state and EXIF overlays compose one wall tile.
// biome-ignore-all lint/a11y/useMediaCaption: paired motion assets have no caption file in the gallery contract.

import { useLanguage } from "@lite-nas/language";
import AccountCircleOutlinedIcon from "@mui/icons-material/AccountCircleOutlined";
import LocalOfferOutlinedIcon from "@mui/icons-material/LocalOfferOutlined";
import MapOutlinedIcon from "@mui/icons-material/MapOutlined";
import PhoneAndroidOutlinedIcon from "@mui/icons-material/PhoneAndroidOutlined";
import PhotoCameraOutlinedIcon from "@mui/icons-material/PhotoCameraOutlined";
import PlayArrowIcon from "@mui/icons-material/PlayArrow";
import StopIcon from "@mui/icons-material/Stop";
import TabletAndroidOutlinedIcon from "@mui/icons-material/TabletAndroidOutlined";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import IconButton from "@mui/material/IconButton";
import Stack from "@mui/material/Stack";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useEffect, useRef, useState } from "react";
import { useCarousel } from "./CarouselContext";
import { useGallery } from "./GalleryContext";
import type { PhotoMetadata } from "./GalleryExif";
import { googleMapsPlaceUrl, googleMapsUrl } from "./GalleryMaps";
import { GalleryVideoTile } from "./GalleryVideoTile";
import { GalleryWallMedia } from "./GalleryWallMedia";
import type { GalleryItem } from "./gallery-model";
import { useStream } from "./StreamContext";
import { useWall } from "./WallContext";

/** Chooses a familiar camera glyph from the reported device name. */
const cameraIcon = (name: string): typeof PhotoCameraOutlinedIcon => {
  if (name.includes("phone")) return PhoneAndroidOutlinedIcon;
  if (name.includes("tablet")) return TabletAndroidOutlinedIcon;
  return PhotoCameraOutlinedIcon;
};

/** Shows one wall photo and reads EXIF only while its parent item has interest. */
export const GalleryPhotoTile = ({
  item,
  onOpen,
  interested,
}: {
  item: GalleryItem;
  onOpen: () => void;
  interested: boolean;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const { metadata: reader } = useGallery();
  const stream = useStream();
  const { selected } = useCarousel();
  const { activeVideoId, setActiveVideoId } = useWall();
  const motionRef = useRef<HTMLVideoElement>(null);
  const [motionPlaying, setMotionPlaying] = useState(false);
  const [motionError, setMotionError] = useState(false);
  const [imageFailed, setImageFailed] = useState(false);
  const [details, setDetails] = useState<PhotoMetadata | null | undefined>(() =>
    reader.cached(item.url),
  );
  const places =
    item.tags?.filter((tag) => tag.category === "LOCATION").map((tag) => tag.value) ?? [];
  const mapUrl = details?.location
    ? googleMapsUrl(details.location)
    : googleMapsPlaceUrl(places[0] ?? "");
  const cameraMake = item.tags?.find((tag) => tag.category === "CAMERA_MAKE")?.value;
  const cameraModel = item.tags?.find((tag) => tag.category === "CAMERA_MODEL")?.value;
  const deviceLabel = [cameraMake, cameraModel].filter(Boolean).join(" · ") || details?.camera;
  const deviceName = (cameraModel ?? details?.camera ?? "").toLowerCase();
  const tagLabel = item.tags?.map((tag) => tag.value).join(" · ") ?? "";
  const DeviceIcon = cameraIcon(deviceName);
  useEffect(() => {
    if (selected !== null || (activeVideoId !== null && activeVideoId !== item.id)) {
      motionRef.current?.pause();
      motionRef.current?.removeAttribute("src");
      setMotionPlaying(false);
      if (activeVideoId === item.id) setActiveVideoId(null);
    }
  }, [activeVideoId, item.id, selected, setActiveVideoId]);
  useEffect(
    () => () => {
      motionRef.current?.pause();
      if (activeVideoId === item.id) setActiveVideoId(null);
    },
    [activeVideoId, item.id, setActiveVideoId],
  );

  /** Starts the associated movie directly from this wall item. */
  const playMotion = (): void => {
    if (!item.motionUrl) return;
    setMotionError(false);
    setActiveVideoId(item.id);
    setMotionPlaying(true);
    const video = motionRef.current;
    const url = stream.original(item.motionUrl);
    if (video && url) {
      video.src = url;
      void video.play().catch(() => {
        // Native controls remain available when the browser blocks immediate playback.
      });
    }
  };

  /** Stops wall playback and restores the still photo. */
  const stopMotion = (): void => {
    motionRef.current?.pause();
    if (motionRef.current) motionRef.current.removeAttribute("src");
    setMotionPlaying(false);
    setActiveVideoId(null);
  };
  useEffect(() => {
    if (!interested) return;
    const cached = reader.cached(item.url);
    if (cached !== undefined) {
      setDetails(cached);
      return;
    }
    let active = true;
    const timer = setTimeout(() => {
      void reader.load(item.url).then((value) => {
        if (active) setDetails(value);
      });
    }, 250);
    return () => {
      active = false;
      clearTimeout(timer);
      reader.cancel(item.url);
    };
  }, [interested, item.url, reader]);

  return (
    <Box
      sx={{
        position: "relative",
        width: "100%",
        height: "100%",
        isolation: "isolate",
      }}
    >
      <Box
        component="button"
        type="button"
        aria-label={`${getLabel("moments.gallery.openFile")} ${item.filename}`}
        onClick={onOpen}
        sx={{
          position: "absolute",
          inset: 0,
          zIndex: 0,
          width: "100%",
          height: "100%",
          p: 0,
          border: 0,
          cursor: "pointer",
          bgcolor: "transparent",
          color: "text.primary",
          textAlign: "left",
          "&:focus-visible": {
            outline: "3px solid",
            outlineColor: "primary.main",
            outlineOffset: -3,
          },
        }}
      >
        {(!imageFailed || !item.motionUrl) && (
          <GalleryWallMedia item={item} onFailure={() => setImageFailed(true)} />
        )}
      </Box>
      {imageFailed && item.motionUrl && (
        <Box sx={{ position: "absolute", inset: 0, zIndex: 1 }}>
          <GalleryVideoTile
            item={{
              ...item,
              kind: "video",
              url: item.motionUrl,
              filename: decodeURIComponent(item.motionUrl.split("/").at(-1) ?? ""),
            }}
          />
        </Box>
      )}
      {item.motionUrl && !imageFailed && (
        <Box
          sx={{
            display: motionPlaying ? "block" : "none",
            position: "absolute",
            inset: 0,
            zIndex: 2,
            bgcolor: "common.black",
          }}
        >
          <video
            ref={motionRef}
            controls
            playsInline
            preload="none"
            onEnded={stopMotion}
            onError={() => {
              setMotionError(true);
              stopMotion();
            }}
            aria-label={`${getLabel("moments.viewer.playLivePhoto")} ${item.filename}`}
            style={{ display: "block", width: "100%", height: "100%", objectFit: "contain" }}
          />
        </Box>
      )}
      {item.motionUrl && !imageFailed && (
        <Button
          size="small"
          variant="contained"
          startIcon={
            motionPlaying ? <StopIcon fontSize="small" /> : <PlayArrowIcon fontSize="small" />
          }
          onPointerDown={(event) => event.stopPropagation()}
          onClick={(event) => {
            event.stopPropagation();
            if (motionPlaying) stopMotion();
            else playMotion();
          }}
          aria-label={`${getLabel(motionPlaying ? "moments.gallery.stopMotion" : "moments.viewer.playLivePhoto")} ${item.filename}`}
          sx={{
            position: "absolute",
            top: 8,
            left: 8,
            zIndex: 30,
            pointerEvents: "auto",
            minWidth: 0,
            px: 1,
            py: 0.25,
            borderRadius: 1,
            color: "common.white",
            bgcolor: "rgba(0,0,0,0.7)",
            "&:hover": { bgcolor: "rgba(0,0,0,0.85)" },
          }}
        >
          Live Photo
        </Button>
      )}
      {motionError && (
        <Typography
          role="status"
          variant="caption"
          sx={{
            position: "absolute",
            top: 42,
            left: 8,
            zIndex: 20,
            color: "common.white",
            bgcolor: "rgba(0,0,0,0.75)",
            px: 1,
            borderRadius: 1,
          }}
        >
          Motion unavailable
        </Typography>
      )}
      <Stack
        className="gallery-wall-hover"
        gap={0.5}
        sx={{
          position: "absolute",
          left: 0,
          right: 0,
          bottom: 0,
          p: 1,
          color: "common.white",
          bgcolor: "rgba(0,0,0,0.76)",
          pointerEvents: "none",
          opacity: 0,
          transform: "translateY(8px)",
          transition: "opacity 180ms ease, transform 180ms ease",
          "@media (prefers-reduced-motion: reduce)": { transition: "none", transform: "none" },
          "@media (hover: none)": { opacity: 1, transform: "none" },
        }}
      >
        <Stack direction="row" alignItems="center" gap={1} sx={{ minWidth: 0 }}>
          <Typography
            variant="body2"
            fontWeight={600}
            noWrap
            title={item.filename}
            sx={{ minWidth: 0, flex: "1 1 auto" }}
          >
            {item.filename}
          </Typography>
          {details?.capturedAt && (
            <Typography
              variant="caption"
              fontWeight={600}
              sx={{ flexShrink: 0, whiteSpace: "nowrap" }}
            >
              {details.capturedAt}
            </Typography>
          )}
        </Stack>
        {(item.uploaderId || tagLabel || item.caption || deviceLabel || mapUrl) && (
          <Stack direction="row" alignItems="center" gap={0.5}>
            {item.uploaderId && (
              <Tooltip
                title={getLabel("moments.gallery.uploadedBy").replace("{userId}", item.uploaderId)}
                arrow
              >
                <Box
                  component="span"
                  tabIndex={0}
                  aria-label={getLabel("moments.gallery.uploadedBy").replace(
                    "{userId}",
                    item.uploaderId,
                  )}
                  sx={{ display: "flex", pointerEvents: "auto", cursor: "help", p: 0.5 }}
                >
                  <AccountCircleOutlinedIcon fontSize="small" />
                </Box>
              </Tooltip>
            )}
            {tagLabel && (
              <Tooltip title={tagLabel} arrow>
                <Box
                  component="span"
                  tabIndex={0}
                  aria-label={tagLabel}
                  sx={{ display: "flex", pointerEvents: "auto", cursor: "help", p: 0.5 }}
                >
                  <LocalOfferOutlinedIcon fontSize="small" />
                </Box>
              </Tooltip>
            )}
            {item.caption && (
              <Tooltip title={item.caption} arrow>
                <Box
                  component="span"
                  tabIndex={0}
                  aria-label={item.caption}
                  sx={{
                    display: "grid",
                    placeItems: "center",
                    width: 24,
                    height: 24,
                    borderRadius: 0.5,
                    bgcolor: "rgba(255,255,255,0.18)",
                    cursor: "help",
                    pointerEvents: "auto",
                  }}
                >
                  <Typography
                    fontWeight={700}
                    fontSize="0.875rem"
                    lineHeight={1}
                    aria-hidden="true"
                  >
                    T
                  </Typography>
                </Box>
              </Tooltip>
            )}
            {deviceLabel && (
              <Tooltip title={deviceLabel} arrow>
                <Box
                  component="span"
                  tabIndex={0}
                  aria-label={deviceLabel}
                  sx={{
                    display: "flex",
                    alignItems: "center",
                    cursor: "help",
                    pointerEvents: "auto",
                    p: 0.5,
                  }}
                >
                  <DeviceIcon fontSize="small" />
                </Box>
              </Tooltip>
            )}
            {mapUrl && (
              <Tooltip
                title={
                  places.join(" · ") ||
                  (details?.location
                    ? `${details.location.latitude.toFixed(6)}, ${details.location.longitude.toFixed(6)}`
                    : getLabel("moments.gallery.showOnMap"))
                }
                arrow
              >
                <IconButton
                  component="a"
                  href={mapUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  size="small"
                  aria-label={getLabel("moments.gallery.showOnMap")}
                  sx={{ color: "common.white", pointerEvents: "auto", p: 0.5 }}
                >
                  <MapOutlinedIcon fontSize="small" />
                </IconButton>
              </Tooltip>
            )}
          </Stack>
        )}
      </Stack>
    </Box>
  );
};
