import { LogSourceCards } from "@components/logging/LogSourceCards";
import { useApi } from "@hooks/useApi";
import { useLanguage } from "@lite-nas/language";
import { journalUnitsResponseSchema } from "@schemas/management/journal";
import { useQuery } from "@tanstack/react-query";
import type { ReactElement, ReactNode } from "react";

/** Lists service units with journal records and lets the browser filter the list locally. */
export const JournalUnitBrowser = ({ actions }: { actions: ReactNode }): ReactElement => {
  const { get } = useApi();
  const { getLabel } = useLanguage();
  const units = useQuery({
    queryKey: ["journal-service-units"],
    gcTime: 0,
    queryFn: async () => {
      const response = await get("/api/journal/units").execute();
      if (!response.ok) throw new Error("journal units unavailable");
      return journalUnitsResponseSchema.parse(await response.json()).data.units;
    },
  });

  return (
    <LogSourceCards
      name="journal-service"
      actions={actions}
      sources={units.data ?? []}
      to={(unit) => `/logging/journal/${encodeURIComponent(unit)}`}
      pending={units.isPending}
      error={units.isError ? getLabel("admin.journal.unitsLoadFailed") : ""}
    />
  );
};
