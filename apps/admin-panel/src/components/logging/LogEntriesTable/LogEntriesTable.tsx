import { useLanguage } from "@lite-nas/language";
import {
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TableSortLabel,
} from "@mui/material";
import type { ReactElement } from "react";
import { type LogColumn, type LogEntry, logLevels } from "./helpers";
import { LogMessage } from "./LogMessage";

/** Displays sortable fields while preserving original log text as plain content. */
export const LogEntriesTable = ({
  entries,
  sort,
  direction,
  onSort,
  name,
  search,
}: {
  entries: LogEntry[];
  sort: LogColumn;
  direction: "asc" | "desc";
  onSort: (column: LogColumn) => void;
  name: "log-file" | "journal";
  search: string;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const columns = ["time", "source", "level", "message"] as const;

  return (
    <TableContainer>
      <Table size="small" data-testid={`${name}-entries`}>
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
          {entries.map(({ id, time, source, level, message }) => (
            <TableRow key={id} data-test-class={`${name}-entry`} data-test-name={id}>
              <TableCell sx={{ whiteSpace: "nowrap" }}>{time}</TableCell>
              <TableCell>{source}</TableCell>
              <TableCell>
                {logLevels.includes(level) ? getLabel(`admin.logFiles.${level}`) : level}
              </TableCell>
              <TableCell
                sx={{ fontFamily: "monospace", overflowWrap: "anywhere", whiteSpace: "pre-wrap" }}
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
