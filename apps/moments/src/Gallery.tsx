import type { ReactElement } from "react";
import { CarouselProvider } from "./CarouselContext";
import { GalleryProvider, type GalleryState } from "./GalleryContext";
import type { GalleryImageAIOptions } from "./GalleryImageAI";
import type { GalleryLayoutMode } from "./GalleryLayout";
import { GalleryViewer } from "./GalleryViewer";
import { GalleryWall } from "./GalleryWall";
import type { GalleryItem } from "./gallery-model";
import { defaultImageUiCooldownMs } from "./schemas";
import { WallProvider } from "./WallContext";

/** Composes the reusable gallery's collection, wall, and viewer state owners. */
export const Gallery = ({
  items,
  layout,
  albumActions,
  collectionActions,
  maxConcurrent,
  imageUiCooldownMs,
  carouselMaxPreviews,
  carouselPreloadCount,
  imageAI,
}: {
  items: readonly GalleryItem[];
  layout: GalleryLayoutMode;
  albumActions?: GalleryState["albumActions"];
  collectionActions?: GalleryState["collectionActions"];
  maxConcurrent?: number;
  imageUiCooldownMs?: number;
  carouselMaxPreviews?: number;
  carouselPreloadCount?: number;
  imageAI?: GalleryImageAIOptions;
}): ReactElement => (
  <GalleryProvider
    items={items}
    albumActions={albumActions}
    collectionActions={collectionActions}
    maxConcurrent={maxConcurrent}
    imageUiCooldownMs={imageUiCooldownMs}
    carouselMaxPreviews={carouselMaxPreviews}
    carouselPreloadCount={carouselPreloadCount}
  >
    <WallProvider
      layout={layout}
      delayMs={imageUiCooldownMs ?? defaultImageUiCooldownMs}
      batchSize={maxConcurrent ?? 10}
    >
      <CarouselProvider>
        <GalleryWall />
        <GalleryViewer imageAI={imageAI} />
      </CarouselProvider>
    </WallProvider>
  </GalleryProvider>
);
