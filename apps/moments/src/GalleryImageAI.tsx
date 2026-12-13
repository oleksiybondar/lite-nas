import { useLanguage } from "@lite-nas/language";
import Button from "@mui/material/Button";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useEffect, useRef, useState } from "react";
import type { GalleryItem } from "./gallery-model";
import { getGalleryScan, startCaptionScan, startTranslationScan } from "./moments-data";
import type { GalleryScan } from "./schemas";

export type GalleryImageAIOptions = {
  galleryId: string;
  canManage: (item: GalleryItem) => boolean;
  onCaptionUpdated: () => void;
};

type Feedback = "working" | "paused" | "failed" | "unavailable" | "complete";

/** Maps a scan status to the feedback shown over the current photo. */
function scanFeedback(status: GalleryScan["status"]): Feedback {
  switch (status) {
    case "COMPLETED":
      return "complete";
    case "FAILED":
    case "CANCELLED":
    case "PARTIAL":
      return "failed";
    case "PAUSED":
      return "paused";
    default:
      return "working";
  }
}

/** Maps a rejected submission to the appropriate feedback for its failure. */
function submissionFeedback(error: unknown): Feedback {
  return error instanceof Error && error.message.includes("503") ? "unavailable" : "failed";
}

/** Reports scan progress until the job finishes or the caller cancels observation. */
function watchGalleryImageJob(
  jobId: string,
  report: (feedback: Feedback) => void,
  finish: (completed: boolean) => void,
): () => void {
  const controller = new AbortController();
  const { signal } = controller;
  let timer: ReturnType<typeof setTimeout>;

  const poll = async (): Promise<void> => {
    const { status } = await getGalleryScan(jobId, signal);
    if (signal.aborted) return;
    const feedback = scanFeedback(status);
    report(feedback);
    if (feedback === "paused" || feedback === "working") {
      timer = setTimeout(checkStatus, 1500);
      return;
    }
    finish(feedback === "complete");
  };
  const checkStatus = () => {
    void poll().catch(() => {
      if (signal.aborted) return;
      report("failed");
      finish(false);
    });
  };
  checkStatus();
  return () => {
    controller.abort();
    clearTimeout(timer);
  };
}

/** Submits caption work for one photo and refreshes its caption when the job completes. */
function useGalleryImageAI(item: GalleryItem, options: GalleryImageAIOptions) {
  const [jobId, setJobId] = useState<string>();
  const [feedback, setFeedback] = useState<Feedback>();
  const [submitting, setSubmitting] = useState(false);
  const updated = useRef(options.onCaptionUpdated);
  updated.current = options.onCaptionUpdated;

  useEffect(() => {
    if (!jobId) return;
    return watchGalleryImageJob(jobId, setFeedback, (completed) => {
      setJobId(undefined);
      if (completed) updated.current();
    });
  }, [jobId]);

  /** Starts the selected caption operation for this photo's original path. */
  const submit = async (operation: "caption" | "translate") => {
    setSubmitting(true);
    setFeedback("working");
    try {
      const path = decodeURIComponent(item.url.slice(2));
      const job = await (operation === "caption"
        ? startCaptionScan(options.galleryId, Boolean(item.caption), path)
        : startTranslationScan(options.galleryId, false, path));
      setJobId(job.id);
    } catch (error) {
      setFeedback(submissionFeedback(error));
    } finally {
      setSubmitting(false);
    }
  };

  return { disabled: submitting || Boolean(jobId), feedback, submit };
}

/** Positions the caption and its controls over the current photo. */
const captionOverlay = {
  position: "absolute",
  bottom: 12,
  right: 12,
  zIndex: 1,
  maxWidth: "75%",
  bgcolor: "rgba(0,0,0,0.72)",
  borderRadius: 1,
  p: 0.75,
} as const;

/** Requests AI caption work for the current photo without changing other gallery items. */
export const GalleryImageAI = ({
  item,
  options,
}: {
  item: GalleryItem;
  options: GalleryImageAIOptions;
}) => {
  const { getLabel } = useLanguage();
  const { disabled, feedback, submit } = useGalleryImageAI(item, options);
  return (
    <Stack spacing={0.5} alignItems="flex-end" sx={captionOverlay}>
      {item.caption && (
        <Typography variant="caption" sx={{ overflowWrap: "anywhere", textAlign: "right" }}>
          {item.caption}
        </Typography>
      )}
      <Stack direction="row" gap={0.5} flexWrap="wrap" justifyContent="flex-end">
        <Button
          size="small"
          color="inherit"
          disabled={disabled}
          onClick={() => void submit("caption")}
        >
          {getLabel(`moments.imageAI.${item.caption ? "regenerate" : "caption"}`)}
        </Button>
        <Button
          size="small"
          color="inherit"
          disabled={disabled || !item.caption}
          onClick={() => void submit("translate")}
        >
          {getLabel("moments.imageAI.translate")}
        </Button>
      </Stack>
      {feedback && (
        <Typography role="status" variant="caption">
          {getLabel(`moments.imageAI.${feedback}`)}
        </Typography>
      )}
    </Stack>
  );
};
