import { type LogEntry, logLevels } from "@components/logging/LogEntriesTable";
import { z } from "zod";
import type { LogFormat } from "./sources";

const patterns = {
  rfc5424:
    /^<(?<priority>\d{1,3})>1 (?<time>\S+) \S+ (?<source>\S+) \S+ \S+ (?:-|(?:\[(?:\\.|[^\]\\])*\])+)(?: (?<message>.*))?$/,
  syslog:
    /^(?<time>\d{4}-\S+|[A-Z][a-z]{2}\s+\d{1,2} \d{2}:\d{2}:\d{2}) \S+ (?<source>[^\s:[]+)(?:\[\d+\])?:\s*(?<message>.*)$/,
  nginxAccess: /^(?<source>\S+) \[(?<time>[^\]]+)\] (?<message>"[^"]*" \d{3} \d+)$/,
  nginxError:
    /^(?<time>\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}:\d{2}) \[(?<level>\w+)\] (?<source>\d+#\d+):\s*(?<message>.*)$/,
  nats: /^\[(?<source>\d+)\] (?<time>\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)?) \[(?<level>[A-Z]+)\]\s*(?<message>.*)$/,
  samba: /^\[(?<time>\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)?),\s*\d+\]\s*(?<message>.*)$/,
} satisfies Record<Exclude<LogFormat, "cloudflared">, RegExp>;

const cloudflaredLine = z.object({
  time: z.string(),
  level: z.string(),
  message: z.string().optional(),
});

/** Reads the fields from a configured Cloudflare JSON line. */
function parseCloudflared(line: string): Record<string, string> | undefined {
  try {
    const result = cloudflaredLine.safeParse(JSON.parse(line));
    if (result.success) return { ...result.data, message: result.data.message ?? line };
  } catch {
    return undefined;
  }
}

/** Maps textual severity aliases to shared display and filter values. */
function normalizeLevel(level = ""): string {
  const aliases: Record<string, string> = {
    emerg: "emergency",
    crit: "critical",
    err: "error",
    warn: "warning",
    inf: "info",
    dbg: "debug",
    trc: "debug",
    ftl: "error",
    fatal: "error",
    wrn: "warning",
  };
  const value = level.toLowerCase();
  return Object.hasOwn(aliases, value) ? (aliases[value] ?? value) : value;
}

/** Converts explicit timestamp layouts into time keys without assigning a year to syslog dates. */
function timestampOrder(time: string): number {
  const nginx = /^(\d{2})\/([A-Z][a-z]{2})\/(\d{4}):(\d{2}:\d{2}:\d{2}) ([+-]\d{4})$/.exec(time);
  if (nginx) {
    const month =
      ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"].indexOf(
        nginx[2] ?? "",
      ) + 1;
    const zone = nginx[5]?.replace(/(\d{2})$/, ":$1");
    return Date.parse(
      `${nginx[3]}-${String(month).padStart(2, "0")}-${nginx[1]}T${nginx[4]}${zone}`,
    );
  }
  if (!/^\d{4}[-/]/.test(time)) return Number.NaN;
  return Date.parse(
    time
      .replaceAll("/", "-")
      .replace(" ", "T")
      .replace(/(\.\d{3})\d+/, "$1"),
  );
}

/** Normalizes the fields returned by the registered parser and keeps unmatched text. */
function logEntry(line: string, id: number, fields?: Record<string, string>): LogEntry {
  const { time = "", source = "", message = line, priority, level } = fields ?? {};
  return {
    id,
    time,
    source,
    message,
    order: timestampOrder(time),
    parsed: fields !== undefined,
    level: priority
      ? (logLevels[Number(priority) % logLevels.length] ?? "")
      : normalizeLevel(level),
  };
}

/** Parses only the registered format and preserves nonmatching lines for inspection. */
export function parseLog(text: string, format?: LogFormat): LogEntry[] {
  return text
    .split(/\r?\n/)
    .filter((line) => line.trim())
    .map((line, id) => {
      const fields =
        format === "cloudflared"
          ? parseCloudflared(line)
          : format && patterns[format].exec(line)?.groups;
      return logEntry(line, id, fields);
    });
}

/** Reads the bounded File Service response, ignoring the partial line at a nonzero offset. */
export async function readLogTail(response: Response): Promise<string> {
  const range = response.headers.get("Content-Range");
  if (range === "bytes */0") return "";
  if (response.status !== 206) throw new Error(logReadError(response.status));
  if (!range) throw new Error("failed");
  const text = await response.text();
  if (range.startsWith("bytes 0-")) return text;
  const boundary = text.indexOf("\n");
  return boundary < 0 ? "" : text.slice(boundary + 1);
}

/** Maps File Service errors onto the available viewer messages. */
function logReadError(status: number): string {
  if (status === 403) return "forbidden";
  if (status === 404) return "unavailable";
  return "failed";
}
