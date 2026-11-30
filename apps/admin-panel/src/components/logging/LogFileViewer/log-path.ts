import { hostPathSchema } from "@lite-nas/file-browser";
import { logFormat } from "./sources";

const nonTextOrMetadata =
  /^(?:lastlog|faillog|[bw]tmp|utmp|tallylog|README(?:\.txt)?|CACHEDIR\.TAG)$/i;
const archives =
  /(?:\.(?:gz|xz|zst|bz2|zip|lz4|old|bak|archive|[0-9]+)|[.-]20\d{2}[-.]?\d{2}[-.]?\d{2}(?:\.log)?)$/i;

/** Accepts conventional current text-log names under the host log directory. */
export function isActiveLog(path: string): boolean {
  if (!path.startsWith("/var/log/") || !hostPathSchema.safeParse(path).success) return false;
  const name = path.slice(path.lastIndexOf("/") + 1);
  if (name.startsWith(".") || archives.test(name) || nonTextOrMetadata.test(name)) return false;
  return (
    logFormat(path) !== undefined ||
    /\.(?:log|out|err|txt|jsonl|ndjson)$/i.test(name) ||
    /^log\./i.test(name) ||
    !name.includes(".")
  );
}
