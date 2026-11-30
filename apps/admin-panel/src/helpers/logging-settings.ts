import { loggingPageSizeSchema } from "@schemas/profile/logging-settings";

const defaultPageSize = 50;
const key = "lite-nas-logging-page-size";

/** Reads the browser's logging table preference, defaulting to 50 rows. */
export function readLoggingPageSize(): number {
  try {
    const result = loggingPageSizeSchema.safeParse(Number(localStorage.getItem(key)));
    return result.success ? result.data : defaultPageSize;
  } catch {
    return defaultPageSize;
  }
}

/** Saves a validated logging table preference in this browser. */
export function saveLoggingPageSize(size: number): void {
  localStorage.setItem(key, String(loggingPageSizeSchema.parse(size)));
}
