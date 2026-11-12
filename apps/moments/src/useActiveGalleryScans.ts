import { useEffect, useState } from "react";
import { listActiveGalleryScans } from "./moments-data";
import type { GalleryScan } from "./schemas";

/** One owner-visible job paired with its gallery name. */
export type ActiveGalleryScan = { galleryName: string; scan: GalleryScan };

/** Polls live jobs while the authenticated Moments header is mounted. */
export const useActiveGalleryScans = () => {
  const [jobs, setJobs] = useState<ActiveGalleryScan[]>([]);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let pending = false;
    const controller = new AbortController();
    const poll = (): void => {
      if (pending || controller.signal.aborted) return;
      pending = true;
      void listActiveGalleryScans(controller.signal)
        .then((items) => {
          if (controller.signal.aborted) return;
          setJobs(items);
          setFailed(false);
        })
        .catch(() => {
          if (!controller.signal.aborted) setFailed(true);
        })
        .finally(() => {
          pending = false;
        });
    };
    poll();
    const timer = window.setInterval(poll, 3000);
    return () => {
      controller.abort();
      window.clearInterval(timer);
    };
  }, []);
  return { jobs, failed };
};
