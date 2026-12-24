import { MetricContext } from "@contexts/metric-context";
import { MetricProvider } from "@providers/MetricProvider";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen } from "@testing-library/react";
import { useContext } from "react";
import { z } from "zod";

const transport = vi.hoisted(() => ({ get: vi.fn() }));

vi.mock("@hooks/useApi", () => ({ useApi: () => ({ get: transport.get }) }));
vi.mock("@hooks/useMonitoringPollingSettings", () => ({
  useMonitoringPollingSettings: () => ({
    historyIntervalMs: 1_000,
    historyResetGapMs: 10_000,
    maxRecords: 180,
    mode: "history",
    snapshotIntervalMs: 1_000,
  }),
}));

const snapshotSchema = z.object({ timestamp: z.string() });
const historySchema = z.array(snapshotSchema);

/** Displays the history size so the test can wait until the bootstrap result is applied. */
function MetricItems() {
  const metrics = useContext(MetricContext);
  return <span>{metrics?.items.length}</span>;
}

test("history polling waits one interval after the first history request", async () => {
  vi.useFakeTimers();
  transport.get.mockReset().mockReturnValue({
    execute: async () => new Response(JSON.stringify([{ timestamp: "2026-06-07T12:00:00Z" }])),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const view = render(
    <QueryClientProvider client={client}>
      <MetricProvider
        storageKey="test"
        historyPath="/history"
        snapshotPath="/snapshot"
        parseHistoryResponse={historySchema.parse}
        parseSnapshotResponse={snapshotSchema.parse}
        getTimestamp={(item) => item.timestamp}
      >
        <MetricItems />
      </MetricProvider>
    </QueryClientProvider>,
  );

  try {
    await act(async () => vi.advanceTimersByTimeAsync(20));
    expect(screen.getByText("1")).toBeTruthy();
    expect(transport.get.mock.calls).toEqual([["/history"]]);

    await act(async () => vi.advanceTimersByTimeAsync(1_000));
    expect(transport.get.mock.calls).toEqual([["/history"], ["/history"]]);
  } finally {
    view.unmount();
    client.clear();
    vi.useRealTimers();
  }
});
