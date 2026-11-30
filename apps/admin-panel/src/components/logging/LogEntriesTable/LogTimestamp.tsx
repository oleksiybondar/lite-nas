import { useLanguage } from "@lite-nas/language";
import type { ReactNode } from "react";

/** Displays a parsed timestamp in local time on two lines, or preserves the source text. */
export function LogTimestamp({
  order,
  fallback,
}: {
  /** Parsed timestamp as milliseconds since the Unix epoch. */
  order: number;
  /** Source timestamp when it lacks a complete or usable date. */
  fallback: string;
}): ReactNode {
  const { language } = useLanguage();
  const timestamp = new Date(order);
  if (Number.isNaN(timestamp.getTime())) return fallback;

  const date = timestamp.toLocaleDateString(language);
  const time = timestamp.toLocaleTimeString(language);
  return (
    <time dateTime={timestamp.toISOString()}>
      {date},
      <br />
      {time}
    </time>
  );
}
