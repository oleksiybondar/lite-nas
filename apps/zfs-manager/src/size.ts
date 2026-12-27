import type { ZFSItem } from "./schemas";

/** Usage categories for pools, datasets, and volumes. */
export type ZFSUsageKey =
  | "used"
  | "usedByDataset"
  | "usedByChildren"
  | "usedBySnapshots"
  | "available";

/** One non-negative byte count used by the stacked storage bar. */
export type ZFSUsageSegment = {
  key: ZFSUsageKey;
  bytes: number;
};

type ZFSUsageItem = Pick<
  ZFSItem,
  "kind" | "used" | "available" | "referenced" | "volsize" | "properties"
>;

const usageProperties: Array<{ key: ZFSUsageKey; property: string }> = [
  { key: "usedByDataset", property: "usedbydataset" },
  { key: "usedByChildren", property: "usedbychildren" },
  { key: "usedBySnapshots", property: "usedbysnapshots" },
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

/** Builds allocated and free space segments for a pool. */
const poolUsageSegments = ({ used, available }: ZFSUsageItem): ZFSUsageSegment[] => {
  const parsedUsed = parseUsageBytes(used);
  const parsedAvailable = parseUsageBytes(available);
  if (parsedUsed === null || parsedAvailable === null) return [];
  return [
    { key: "used", bytes: parsedUsed },
    { key: "available", bytes: parsedAvailable },
  ];
};

/** Builds logical used and free space segments for a volume. */
const volumeUsageSegments = ({ referenced, volsize }: ZFSUsageItem): ZFSUsageSegment[] => {
  const size = parseUsageBytes(volsize);
  const referencedBytes = parseUsageBytes(referenced);
  if (size === null || referencedBytes === null) return [];
  const used = Math.min(referencedBytes, size);
  return [
    { key: "used", bytes: used },
    { key: "available", bytes: size - used },
  ];
};

/** Builds accounting and quota-aware availability segments for a dataset. */
const datasetUsageSegments = ({ available, properties }: ZFSUsageItem): ZFSUsageSegment[] => {
  const accounting = usageProperties.flatMap(({ key, property }) => {
    const bytes = parseUsageBytes(properties[property]);
    return bytes === null ? [] : [{ key, bytes }];
  });
  const availableBytes = parseUsageBytes(available);
  return availableBytes === null
    ? accounting
    : [...accounting, { key: "available", bytes: availableBytes }];
};

/** Builds pool, quota-aware dataset, or logical-volume capacity segments for the chart. */
export const getZFSUsageSegments = (item: ZFSUsageItem): ZFSUsageSegment[] => {
  if (item.kind === "pool") return poolUsageSegments(item);
  if (item.kind === "volume") return volumeUsageSegments(item);
  return datasetUsageSegments(item);
};
