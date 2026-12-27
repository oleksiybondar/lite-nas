import { useLanguage } from "@lite-nas/language";
import {
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TableSortLabel,
} from "@mui/material";
import type { ReactElement } from "react";
import type { LogColumn, LogEntry } from "./helpers";
import { LogLevel } from "./LogLevel";
import { LogMessage } from "./LogMessage";
import { LogTimestamp } from "./LogTimestamp";

const tableSx = {
  "& tbody tr:nth-of-type(even)": { bgcolor: "action.hover" },
  "& tbody td": { verticalAlign: "top", py: 1.25 },
  "& thead th": { bgcolor: "background.paper", fontWeight: 700 },
};

const timeSx = {
  whiteSpace: "nowrap",
  color: "text.secondary",
  fontVariantNumeric: "tabular-nums",
};

const messageSx = {
  width: "65%",
  color: "text.primary",
  lineHeight: 1.55,
  overflowWrap: "anywhere",
  whiteSpace: "pre-wrap",
  "& mark": { bgcolor: "warning.light", color: "warning.contrastText" },
};

/** Uses a fixed-width font for source text and the UI font for parsed messages. */
function messageFont(raw: boolean, parsed: boolean | undefined): string {
  return raw || parsed === false ? "monospace" : "inherit";
}

/** Displays sortable fields while preserving original log text as plain content. */
export const LogEntriesTable = ({
  entries,
  sort,
  direction,
  onSort,
  name,
  search,
  raw,
}: {
  entries: LogEntry[];
  sort: LogColumn;
  direction: "asc" | "desc";
  onSort: (column: LogColumn) => void;
  name: "log-file" | "journal";
  search: string;
  raw: boolean;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const columns: LogColumn[] = raw ? ["message"] : ["level", "time", "source", "message"];

  return (
    <TableContainer component={Paper} variant="outlined">
      <Table size="small" data-testid={`${name}-entries`} sx={tableSx}>
        <TableHead>
          <TableRow>
            {columns.map((column) => (
              <TableCell key={column} sortDirection={sort === column ? direction : false}>
                <TableSortLabel
                  active={sort === column}
                  direction={sort === column ? direction : "asc"}
                  onClick={() => onSort(column)}
                  data-test-class={`${name}-sort-column`}
                  data-test-name={column}
                >
                  {getLabel(`admin.logFiles.${column}`)}
                </TableSortLabel>
              </TableCell>
            ))}
          </TableRow>
        </TableHead>
        <TableBody>
          {entries.map(({ id, time, order, source, level, message, parsed }) => (
            <TableRow key={id} data-test-class={`${name}-entry`} data-test-name={id}>
              {!raw && (
                <>
                  <TableCell sx={{ width: "1%" }}>
                    <LogLevel level={level} parsed={parsed} />
                  </TableCell>
                  <TableCell sx={timeSx}>
                    <LogTimestamp order={order} fallback={time} />
                  </TableCell>
                  <TableCell sx={{ color: "primary.main", overflowWrap: "anywhere" }}>
                    {source}
                  </TableCell>
                </>
              )}
              <TableCell
                sx={{
                  ...messageSx,
                  minWidth: raw ? 0 : 280,
                  fontFamily: messageFont(raw, parsed),
                }}
              >
                <LogMessage message={message} search={search} />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableContainer>
  );
};
