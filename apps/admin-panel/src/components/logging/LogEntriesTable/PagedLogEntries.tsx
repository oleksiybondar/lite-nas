import { useLanguage } from "@lite-nas/language";
import { TablePagination } from "@mui/material";
import { type ReactElement, useMemo, useState } from "react";
import { compareLogs, type LogColumn, type LogEntry } from "./helpers";
import { LogEntriesTable } from "./LogEntriesTable";

const pageSize = 25;

/** Sorts the loaded entries and renders one page at a time. */
export const PagedLogEntries = ({
  entries,
  name,
  search,
}: {
  entries: readonly LogEntry[];
  name: "log-file" | "journal";
  search: string;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const [sort, setSort] = useState<{ column: LogColumn; direction: "asc" | "desc" }>({
    column: "time",
    direction: "desc",
  });
  const [page, setPage] = useState(0);
  const currentPage = Math.min(page, Math.max(0, Math.ceil(entries.length / pageSize) - 1));
  const sorted = useMemo(() => {
    const direction = sort.direction === "asc" ? 1 : -1;
    return [...entries].sort((left, right) => compareLogs(left, right, sort.column) * direction);
  }, [entries, sort]);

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
      />
      {entries.length > pageSize && (
        <TablePagination
          component="div"
          count={entries.length}
          page={currentPage}
          rowsPerPage={pageSize}
          rowsPerPageOptions={[]}
          data-testid={`${name}-pagination`}
          onPageChange={(_event, nextPage) => setPage(nextPage)}
          getItemAriaLabel={(type) => getLabel(`admin.logFiles.pagination.${type}`)}
          labelDisplayedRows={({ from, to, count }) =>
            getLabel("admin.logFiles.pagination.range")
              .replace("{from}", String(from))
              .replace("{to}", String(to))
              .replace("{count}", String(count))
          }
        />
      )}
    </>
  );
};
