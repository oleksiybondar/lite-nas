import { type LogEntry, logLevels } from "@components/logging/LogEntriesTable";
import type { JournalEntry } from "@schemas/management/journal";

/** Formats a valid journal timestamp without changing a malformed source value. */
function displayJournalTime(order: number, fallback: string): string {
  return Number.isFinite(order) && order > 0 ? new Date(order).toLocaleString() : fallback;
}

/** Adapts a journal cursor and its microsecond timestamp to a structured log table row. */
export function journalLogEntry(entry: JournalEntry, getLabel: (key: string) => string): LogEntry {
  const order = Number(entry.timestamp) / 1000;
  const source = entry.unit || entry.identifier || getLabel("admin.journal.unknownSource");
  return {
    id: entry.cursor,
    time: displayJournalTime(order, entry.timestamp),
    order,
    source: entry.pid ? `${source} · PID ${entry.pid}` : source,
    level: logLevels[Number(entry.priority)] ?? entry.priority ?? "",
    message: entry.message || getLabel("admin.journal.unavailableMessage"),
  };
}
