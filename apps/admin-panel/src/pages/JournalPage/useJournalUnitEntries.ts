import { useApi } from "@hooks/useApi";
import {
  type JournalEntry,
  journalQuerySchema,
  journalResponseSchema,
} from "@schemas/management/journal";
import { useInfiniteQuery } from "@tanstack/react-query";
import type { z } from "zod";

/** The validated server chunk used by the infinite query. */
type JournalChunk = z.infer<typeof journalResponseSchema>["data"];

/** Fetches cursor-bounded chunks for a selected service using the journal query contract. */
export function useJournalUnitEntries(unit: string) {
  const { get } = useApi();
  const result = useInfiniteQuery({
    queryKey: ["journal-unit", unit],
    initialPageParam: "",
    gcTime: 0,
    getNextPageParam: (page: JournalChunk) => (page.has_more ? page.next_cursor : undefined),
    queryFn: async ({ pageParam }): Promise<JournalChunk> => {
      const query = journalQuerySchema.parse({
        unit,
        cursor: pageParam,
        since: "",
        until: "",
        message: "",
        priority: "",
        limit: 50,
      });
      const params = new URLSearchParams({ unit: query.unit, limit: String(query.limit) });
      if (query.cursor) params.set("cursor", query.cursor);
      const response = await get(`/api/journal?${params}`).execute();
      if (!response.ok) throw new Error("journal query failed");
      return journalResponseSchema.parse(await response.json()).data;
    },
  });
  const rows = result.data?.pages.flatMap((page) => page.entries) ?? [];
  const entries = new Map<string, JournalEntry>(rows.map((row) => [row.cursor, row]));
  return {
    entries: Array.from(entries.values()),
    loading: result.isFetching,
    failed: result.isError,
    hasMore: result.hasNextPage,
    loadMore: () => void result.fetchNextPage(),
  };
}
