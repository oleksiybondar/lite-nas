import { useApi } from "@hooks/useApi";
import { useLanguage } from "@lite-nas/language";
import { Alert, Autocomplete, Stack, TextField } from "@mui/material";
import { journalUnitsResponseSchema } from "@schemas/management/journal";
import { useQuery } from "@tanstack/react-query";
import { type ReactElement, useState } from "react";
import { JournalUnitDialog } from "./JournalUnitDialog";

/** Lists service units with journal records and lets the browser filter the list locally. */
export const JournalUnitBrowser = (): ReactElement => {
  const { get } = useApi();
  const { getLabel } = useLanguage();
  const [selected, setSelected] = useState<string | null>(null);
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
    <Stack spacing={1}>
      {units.isError && <Alert severity="error">{getLabel("admin.journal.unitsLoadFailed")}</Alert>}
      <Autocomplete
        options={units.data ?? []}
        value={selected}
        loading={units.isPending}
        loadingText={getLabel("common.loading")}
        noOptionsText={getLabel("admin.journal.noUnits")}
        clearText={getLabel("admin.journal.clearUnit")}
        openText={getLabel("admin.journal.openUnits")}
        closeText={getLabel("admin.journal.close")}
        data-testid="journal-service-list"
        openOnFocus
        onChange={(_event, unit) => setSelected(unit)}
        renderOption={({ key, ...props }, unit) => (
          <li key={key} {...props} data-test-class="journal-service-option" data-test-name={unit}>
            {unit}
          </li>
        )}
        renderInput={(params) => (
          <TextField {...params} label={getLabel("admin.journal.services")} />
        )}
      />
      {selected && (
        <JournalUnitDialog key={selected} unit={selected} onClose={() => setSelected(null)} />
      )}
    </Stack>
  );
};
