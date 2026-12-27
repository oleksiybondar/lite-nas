/** Normalized severity in ascending syslog priority order. */
export const logLevels: readonly string[] = [
  "emergency",
  "alert",
  "critical",
  "error",
  "warning",
  "notice",
  "info",
  "debug",
];

/** A line ready for filtering, sorting and display. */
export type LogEntry = {
  id: number | string;
  time: string;
  source: string;
  level: string;
  message: string;
  order: number;
  parsed?: boolean;
};

/** The fields used to compare log entries. */
export type LogColumn = "time" | "source" | "level" | "message";

/** Retains file order for equal or missing timestamps in plain files. */
function compareFilePosition(left: LogEntry["id"], right: LogEntry["id"]): number {
  return typeof left === "number" && typeof right === "number" ? left - right : 0;
}

/** Compares timestamps chronologically, using file order for records without a full date. */
function compareTime(left: LogEntry, right: LogEntry): number {
  const leftTime = Number.isFinite(left.order) ? left.order : Number.NEGATIVE_INFINITY;
  const rightTime = Number.isFinite(right.order) ? right.order : Number.NEGATIVE_INFINITY;
  if (leftTime === rightTime) return compareFilePosition(left.id, right.id);
  return leftTime < rightTime ? -1 : 1;
}

/** Sorts the currently loaded entries by the selected field. */
export function compareLogs(left: LogEntry, right: LogEntry, column: LogColumn): number {
  if (column === "time") return compareTime(left, right);
  if (column === "level") return logLevels.indexOf(left.level) - logLevels.indexOf(right.level);
  return left[column].localeCompare(right[column]);
}

/** Matches a normalized search term against fields of a loaded log entry. */
export function matchesLogEntry(entry: LogEntry, term: string): boolean {
  return [entry.time, entry.source, entry.level, entry.message].some((value) =>
    value.toLowerCase().includes(term),
  );
}
