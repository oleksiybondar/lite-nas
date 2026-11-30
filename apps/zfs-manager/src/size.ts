import type { ZFSItem } from "./schemas";

/** ZFS usage categories available from the dataset and volume property set. */
export type ZFSUsageKey = "usedByDataset" | "usedByChildren" | "usedBySnapshots" | "available";

/** One non-negative byte count used by the stacked storage bar. */
export type ZFSUsageSegment = {
  key: ZFSUsageKey;
  bytes: number;
};

const usageProperties: Array<{ key: ZFSUsageKey; property: string }> = [
  { key: "usedByDataset", property: "usedbydataset" },
  { key: "usedByChildren", property: "usedbychildren" },
  { key: "usedBySnapshots", property: "usedbysnapshots" },
  { key: "available", property: "available" },
];

/** Parses one non-negative raw byte count or reports that it is unavailable. */
const parseUsageBytes = (value: string | undefined): number | null => {
  if (value === undefined || value.trim() === "" || value === "-") return null;
  const bytes = Number(value);
  return Number.isFinite(bytes) && bytes >= 0 ? bytes : null;
};

/** Formats raw byte counts using decimal KB, MB, GB, TB, and PB units. */
export const formatZFSSize = (value: string): string => {
  const bytes = Number(value);
  if (!value.trim() || !Number.isFinite(bytes) || bytes < 0) return value.trim() || "-";

  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  let scaled = bytes;
  let unitIndex = 0;
  while (scaled >= 1000 && unitIndex < units.length - 1) {
    scaled /= 1000;
    unitIndex += 1;
  }

  return `${Number(scaled.toFixed(2))} ${units[unitIndex]}`;
};

/** Reads the byte-valued ZFS accounting properties for a usage chart. */
export const getZFSUsageSegments = (item: Pick<ZFSItem, "properties">): ZFSUsageSegment[] =>
  usageProperties.flatMap(({ key, property }) => {
    const bytes = parseUsageBytes(item.properties[property]);
    return bytes === null ? [] : [{ key, bytes }];
  });
