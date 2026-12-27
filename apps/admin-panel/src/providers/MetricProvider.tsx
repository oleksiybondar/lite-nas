import { MetricContext } from "@contexts/metric-context";
import { useMetricQuery } from "@domain/monitoring/hooks/useMetricQuery";
import type { MetricContextValue, MetricResponseParser } from "@dto/monitoring/metric";
import {
  appendSnapshotToMetricSeries,
  mergeHistoryIntoMetricSeries,
  normalizeMetricSeriesItems,
  trimMetricSeries,
} from "@helpers/metric-series";
import { useMonitoringPollingSettings } from "@hooks/useMonitoringPollingSettings";
import type { UseQueryResult } from "@tanstack/react-query";
import type { PropsWithChildren, ReactElement } from "react";
import { useEffect, useMemo, useRef, useState } from "react";

type MetricProviderProps<TItem> = PropsWithChildren<{
  /**
   * Stable source identifier reused by monitoring polling settings.
   */
  storageKey: string;
  /** Whether this source should fetch history and poll. */
  enabled?: boolean;
  /**
   * History endpoint used for initial bootstrap and history polling mode.
   */
  historyPath: string;
  /**
   * Snapshot endpoint used for snapshot polling mode.
   */
  snapshotPath: string;
  /**
   * Parses and validates one history transport response.
   */
  parseHistoryResponse: MetricResponseParser<TItem[]>;
  /**
   * Parses and validates one snapshot transport response.
   */
  parseSnapshotResponse: MetricResponseParser<TItem>;
  /**
   * Resolves the timestamp identity used by merge helpers.
   */
  getTimestamp: (item: TItem) => string;
}>;

/**
 * Provides one generic metrics polling slice backed by history bootstrap and active polling.
 */
export const MetricProvider = <TItem,>({
  children,
  enabled = true,
  getTimestamp,
  historyPath,
  parseHistoryResponse,
  parseSnapshotResponse,
  snapshotPath,
  storageKey,
}: MetricProviderProps<TItem>): ReactElement => {
  const { historyIntervalMs, historyResetGapMs, maxRecords, mode, snapshotIntervalMs } =
    useMonitoringPollingSettings();
  const sessionId = useMetricSessionId(mode);
  const historyQuery = useMetricQuery<TItem[]>({
    enabled,
    errorMessage: `Failed to load ${storageKey} history metrics.`,
    parser: parseHistoryResponse,
    path: historyPath,
    queryKey: ["metric", storageKey, "history", sessionId],
    refetchIntervalMs: mode === "history" ? historyIntervalMs : false,
  });
  const snapshotQuery = useMetricQuery<TItem>({
    enabled: enabled && mode === "snapshot" && historyQuery.isSuccess,
    errorMessage: `Failed to load ${storageKey} snapshot metrics.`,
    parser: parseSnapshotResponse,
    path: snapshotPath,
    queryKey: ["metric", storageKey, "snapshot", sessionId],
    refetchIntervalMs: snapshotIntervalMs,
  });
  const items = useMetricItems({
    snapshotQuery,
    historyQuery,
    getTimestamp,
    historyResetGapMs,
    maxRecords,
    mode,
    sessionId,
  });

  const value = useMemo<MetricContextValue<TItem>>(() => {
    return buildMetricContextValue({ snapshotQuery, historyQuery, items, mode });
  }, [snapshotQuery, historyQuery, items, mode]);

  return <MetricContext.Provider value={value}>{children}</MetricContext.Provider>;
};

type UseMetricItemsOptions<TItem> = {
  snapshotQuery: UseQueryResult<TItem, Error>;
  historyQuery: UseQueryResult<TItem[], Error>;
  getTimestamp: (item: TItem) => string;
  historyResetGapMs: number;
  maxRecords: number;
  mode: MetricContextValue<TItem>["mode"];
  sessionId: number;
};

const useMetricItems = <TItem,>({
  snapshotQuery,
  historyQuery,
  getTimestamp,
  historyResetGapMs,
  maxRecords,
  mode,
  sessionId,
}: UseMetricItemsOptions<TItem>): TItem[] => {
  const [items, setItems] = useState<TItem[]>([]);

  useEffect(() => {
    if (sessionId === 0) {
      return;
    }

    setItems([]);
  }, [sessionId]);

  useEffect(() => {
    if (mode !== "snapshot" || !historyQuery.data) {
      return;
    }

    setItems(
      trimMetricSeries(normalizeMetricSeriesItems(historyQuery.data, getTimestamp), maxRecords),
    );
  }, [historyQuery.data, getTimestamp, maxRecords, mode]);

  useEffect(() => {
    const history = historyQuery.data;
    if (mode !== "history" || history === undefined) return;
    setItems((currentItems) =>
      mergeHistoryIntoMetricSeries({
        currentItems,
        getTimestamp,
        historyResetGapMs,
        incomingItems: history,
        maxRecords,
      }),
    );
  }, [historyQuery.data, getTimestamp, historyResetGapMs, maxRecords, mode]);

  useEffect(() => {
    const snapshot = snapshotQuery.data;
    if (mode !== "snapshot" || snapshot === undefined) return;
    setItems((currentItems) =>
      appendSnapshotToMetricSeries({
        currentItems,
        getTimestamp,
        maxRecords,
        snapshotItem: snapshot,
      }),
    );
  }, [snapshotQuery.data, getTimestamp, maxRecords, mode]);

  return items;
};

const useMetricSessionId = (mode: MetricContextValue<unknown>["mode"]): number => {
  const [sessionId, setSessionId] = useState(0);
  const previousModeRef = useRef(mode);

  useEffect(() => {
    if (previousModeRef.current === mode) {
      return;
    }

    previousModeRef.current = mode;
    setSessionId((currentSessionId) => currentSessionId + 1);
  }, [mode]);

  return sessionId;
};

type BuildMetricContextValueOptions<TItem> = {
  snapshotQuery: UseQueryResult<TItem, Error>;
  historyQuery: UseQueryResult<TItem[], Error>;
  items: TItem[];
  mode: MetricContextValue<TItem>["mode"];
};

const buildMetricContextValue = <TItem,>({
  snapshotQuery,
  historyQuery,
  items,
  mode,
}: BuildMetricContextValueOptions<TItem>): MetricContextValue<TItem> => {
  return {
    error: snapshotQuery.error ?? historyQuery.error ?? null,
    isError: snapshotQuery.isError || historyQuery.isError,
    isFetching: snapshotQuery.isFetching || historyQuery.isFetching,
    isLoading: historyQuery.isLoading,
    items,
    latestItem: items.at(-1) ?? null,
    mode,
    refetch: async (): Promise<unknown> => {
      if (mode === "history" || !historyQuery.isSuccess) {
        return historyQuery.refetch();
      }

      return snapshotQuery.refetch();
    },
  };
};
