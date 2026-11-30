import { useLanguage } from "@lite-nas/language";
import { Box, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";
import type { ZFSItem } from "./schemas";
import { formatZFSSize, getZFSUsageSegments, type ZFSUsageKey, type ZFSUsageSegment } from "./size";

const segmentColors: Record<ZFSUsageKey, string> = {
  usedByDataset: "error.main",
  usedByChildren: "warning.main",
  usedBySnapshots: "info.main",
  available: "success.main",
};

/** Creates localized alternative text for a usage bar. */
const usageDescription = (segments: ZFSUsageSegment[], getLabel: (key: string) => string): string =>
  segments
    .map(({ key, bytes }) => `${getLabel(`zfs.${key}`)}: ${formatZFSSize(String(bytes))}`)
    .join(", ");

/** Renders the proportional color segments for total space consumption. */
const UsageBar = ({
  segments,
  total,
  description,
}: {
  segments: ZFSUsageSegment[];
  total: number;
  description: string;
}): ReactElement => (
  <Box
    role="img"
    aria-label={description}
    sx={{
      display: "flex",
      height: 14,
      width: "100%",
      overflow: "hidden",
      borderRadius: 1,
      bgcolor: "action.hover",
    }}
  >
    {total > 0 &&
      segments.map(
        ({ key, bytes }) =>
          bytes > 0 && (
            <Box
              key={key}
              sx={{
                width: `${(bytes / total) * 100}%`,
                bgcolor: segmentColors[key],
              }}
            />
          ),
      )}
  </Box>
);

/** Renders values and color keys for every available usage category. */
const UsageLegend = ({ segments }: { segments: ZFSUsageSegment[] }): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <Stack direction="row" spacing={1.5} useFlexGap flexWrap="wrap">
      {segments.map(({ key, bytes }) => (
        <Stack key={key} direction="row" spacing={0.5} alignItems="center">
          <Box
            aria-hidden="true"
            sx={{
              width: 9,
              height: 9,
              flex: "0 0 auto",
              borderRadius: "50%",
              bgcolor: segmentColors[key],
            }}
          />
          <Typography variant="caption">
            {getLabel(`zfs.${key}`)}: {formatZFSSize(String(bytes))}
          </Typography>
        </Stack>
      ))}
    </Stack>
  );
};

/** Shows the dataset, child, snapshot, and available-space proportions. */
export const ZFSUsageChart = ({ item }: { item: ZFSItem }): ReactElement | null => {
  const { getLabel } = useLanguage();
  const segments = getZFSUsageSegments(item);
  if (segments.length === 0) return null;
  const total = segments.reduce((sum, segment) => sum + segment.bytes, 0);
  return (
    <Stack spacing={0.75} sx={{ flex: "1 1 280px", minWidth: 0 }}>
      <UsageBar
        segments={segments}
        total={total}
        description={usageDescription(segments, getLabel)}
      />
      <UsageLegend segments={segments} />
    </Stack>
  );
};
