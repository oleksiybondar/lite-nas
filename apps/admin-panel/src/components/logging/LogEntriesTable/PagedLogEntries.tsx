import { LogPagination } from "@components/logging/LogPagination";
import { readLoggingPageSize } from "@helpers/logging-settings";
import { type ReactElement, useMemo, useState } from "react";
import { compareLogs, type LogColumn, type LogEntry } from "./helpers";
import { LogEntriesTable } from "./LogEntriesTable";

type LogSort = { column: LogColumn; direction: "asc" | "desc" };

/** Returns a sorted copy without mutating the result set. */
function sortLogEntries(entries: readonly LogEntry[], { column, direction }: LogSort): LogEntry[] {
  const multiplier = direction === "asc" ? 1 : -1;
  return [...entries].sort((left, right) => compareLogs(left, right, column) * multiplier);
}

/** Sorts the loaded entries and renders one page at a time. */
export const PagedLogEntries = ({
  entries,
  name,
  search,
  raw = false,
}: {
  entries: readonly LogEntry[];
  name: "log-file" | "journal";
  search: string;
  raw?: boolean;
}): ReactElement => {
  const [sort, setSort] = useState<LogSort>({
    column: "time",
    direction: "desc",
  });
  const pageSize = readLoggingPageSize();
  const [page, setPage] = useState(0);
  const currentPage = Math.min(page, Math.max(0, Math.ceil(entries.length / pageSize) - 1));
  const sorted = useMemo(() => sortLogEntries(entries, sort), [entries, sort]);

  /** Selects a column and returns to the first page of its new sort order. */
  const changeSort = (column: LogColumn): void => {
    const next = sort.column === column && sort.direction === "asc" ? "desc" : "asc";
    setSort({ column, direction: next });
    setPage(0);
  };

  return (
    <>
      <LogEntriesTable
        entries={sorted.slice(currentPage * pageSize, (currentPage + 1) * pageSize)}
        sort={sort.column}
        direction={sort.direction}
        onSort={changeSort}
        name={name}
        search={search}
        raw={raw}
      />
      <LogPagination
        count={entries.length}
        page={currentPage}
        pageSize={pageSize}
        testId={`${name}-pagination`}
        onPageChange={setPage}
      />
    </>
  );
};
