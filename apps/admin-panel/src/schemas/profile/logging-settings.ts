import { z } from "zod";

/** Supported entry counts for the Log Files and Journal tables. */
export const loggingPageSizes = [25, 50, 100, 200] as const;
export const loggingPageSizeSchema = z.literal(loggingPageSizes);
