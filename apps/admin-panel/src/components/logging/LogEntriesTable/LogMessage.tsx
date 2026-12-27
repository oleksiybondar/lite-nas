import type { ReactNode } from "react";

/** Marks literal matches in a journal message without injecting HTML. */
export const LogMessage = ({ message, search }: { message: string; search: string }): ReactNode => {
  if (!search) return message;
  const lower = message.toLowerCase();
  const needle = search.toLowerCase();
  const parts: ReactNode[] = [];
  let start = 0;
  let match = lower.indexOf(needle);
  while (match >= 0) {
    parts.push(message.slice(start, match));
    parts.push(<mark key={match}>{message.slice(match, match + search.length)}</mark>);
    start = match + search.length;
    match = lower.indexOf(needle, start);
  }
  parts.push(message.slice(start));
  return parts;
};
