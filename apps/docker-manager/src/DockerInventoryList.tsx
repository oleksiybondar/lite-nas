import { useLanguage } from "@lite-nas/language";
import { readDockerInventoryPageSize } from "@lite-nas/settings";
import { Pagination, Stack, Typography } from "@mui/material";
import { type ReactElement, useEffect, useState } from "react";
import type { DockerView } from "./schemas";

/** Paginates filtered inventory items and keeps the current page valid after refreshes. */
export const DockerInventoryList = <Item,>({
  view,
  items,
  renderItem,
}: {
  view: DockerView;
  items: Item[];
  renderItem: (item: Item) => ReactElement;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const [pageSize] = useState(() => readDockerInventoryPageSize(view));
  const [requestedPage, setPage] = useState(1);
  const pageCount = Math.max(1, Math.ceil(items.length / pageSize));
  const page = Math.min(requestedPage, pageCount);
  const itemName = view === "containers" ? "container" : "image";
  const start = (page - 1) * pageSize;

  useEffect(() => {
    setPage((current) => Math.min(current, pageCount));
  }, [pageCount]);

  return (
    <Stack spacing={1.5} data-testid={`docker-${itemName}-list`}>
      {pageCount > 1 && (
        <Pagination
          aria-label={getLabel(
            view === "containers" ? "docker.pagination" : "docker.imagePagination",
          )}
          count={pageCount}
          data-testid={`docker-${itemName}-pagination`}
          getItemAriaLabel={(type, itemPage) => {
            if (type === "page") {
              return getLabel("docker.goToPage").replace("{page}", String(itemPage));
            }
            return getLabel(`docker.pageAction.${type}`);
          }}
          onChange={(_, nextPage) => setPage(nextPage)}
          page={page}
          size="small"
          siblingCount={0}
        />
      )}
      {items.length === 0 && (
        <Typography>
          {getLabel(view === "containers" ? "docker.noContainers" : "docker.noImages")}
        </Typography>
      )}
      {items.slice(start, start + pageSize).map(renderItem)}
    </Stack>
  );
};
