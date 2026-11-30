import { type LogEntry, logLevels } from "@components/logging/LogEntriesTable";
import type { JournalEntry } from "@schemas/management/journal";

/** Adapts a journal cursor and its microsecond timestamp to a structured log table row. */
export function journalLogEntry(entry: JournalEntry, getLabel: (key: string) => string): LogEntry {
  const milliseconds = Number(entry.timestamp) / 1000;
  const source = entry.unit || entry.identifier || getLabel("admin.journal.unknownSource");
  return {
    id: entry.cursor,
    time: entry.timestamp,
    order: milliseconds > 0 ? milliseconds : Number.NaN,
    source: entry.pid ? `${source} · PID ${entry.pid}` : source,
    level: logLevels[Number(entry.priority)] ?? entry.priority ?? "",
    message: entry.message || getLabel("admin.journal.unavailableMessage"),
  };
}
