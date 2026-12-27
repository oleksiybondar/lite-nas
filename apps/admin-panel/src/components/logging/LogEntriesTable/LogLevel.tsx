import { useLanguage } from "@lite-nas/language";
import BugReportOutlinedIcon from "@mui/icons-material/BugReportOutlined";
import ErrorOutlineIcon from "@mui/icons-material/ErrorOutline";
import InfoOutlinedIcon from "@mui/icons-material/InfoOutlined";
import PriorityHighIcon from "@mui/icons-material/PriorityHigh";
import WarningAmberIcon from "@mui/icons-material/WarningAmber";
import { Box, Tooltip } from "@mui/material";
import type { ReactNode } from "react";

const critical = { Icon: PriorityHighIcon, color: "error.main" };
const info = { Icon: InfoOutlinedIcon, color: "info.main" };
const levels = {
  emergency: critical,
  alert: critical,
  critical,
  error: { Icon: ErrorOutlineIcon, color: "error.main" },
  warning: { Icon: WarningAmberIcon, color: "warning.main" },
  notice: info,
  info,
  debug: { Icon: BugReportOutlinedIcon, color: "text.secondary" },
};

/** Uses an icon and accessible tooltip to identify the severity or an unparsed line. */
export function LogLevel({
  level,
  parsed,
}: {
  level: string;
  parsed: boolean | undefined;
}): ReactNode {
  const { getLabel } = useLanguage();
  if (parsed !== false && !level) return null;
  const known = Object.hasOwn(levels, level) ? levels[level as keyof typeof levels] : undefined;
  const { Icon, color } = known ?? { Icon: InfoOutlinedIcon, color: "text.secondary" };
  const label = resolveLogLevelLabel(level, parsed === false, known !== undefined, getLabel);
  return (
    <Tooltip title={label}>
      <Box component="span" tabIndex={0} sx={{ display: "inline-flex", color }}>
        <Icon fontSize="small" data-testid={`log-level-icon-${level || "unparsed"}`} />
      </Box>
    </Tooltip>
  );
}

/** Uses a localized label for recognized levels and preserves other source values. */
function resolveLogLevelLabel(
  level: string,
  unparsed: boolean,
  known: boolean,
  getLabel: (key: string) => string,
): string {
  if (unparsed) return getLabel("admin.logFiles.unparsedLine");
  return known ? getLabel(`admin.logFiles.${level}`) : level;
}
