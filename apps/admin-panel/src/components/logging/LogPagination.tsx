import { useLanguage } from "@lite-nas/language";
import { TablePagination } from "@mui/material";
import type { ReactElement } from "react";

/** Navigates a zero-based page index within the currently loaded matches. */
export const LogPagination = ({
  count,
  page,
  pageSize,
  testId,
  onPageChange,
}: {
  count: number;
  page: number;
  pageSize: number;
  testId: string;
  onPageChange: (page: number) => void;
}): ReactElement | null => {
  const { getLabel } = useLanguage();
  if (count <= pageSize) return null;

  return (
    <TablePagination
      component="div"
      count={count}
      page={page}
      rowsPerPage={pageSize}
      rowsPerPageOptions={[]}
      data-testid={testId}
      onPageChange={(_event, nextPage) => onPageChange(nextPage)}
      getItemAriaLabel={(type) => getLabel(`admin.logFiles.pagination.${type}`)}
      labelDisplayedRows={({ from, to, count }) =>
        getLabel("admin.logFiles.pagination.range")
          .replace("{from}", String(from))
          .replace("{to}", String(to))
          .replace("{count}", String(count))
      }
    />
  );
};
