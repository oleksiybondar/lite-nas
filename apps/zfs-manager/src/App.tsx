import { LanguageProvider, type LanguageTransport } from "@lite-nas/language";
import { SharedThemeProvider } from "@lite-nas/theme/SharedThemeProvider";
import type { ReactElement } from "react";
import { viewSchema } from "./schemas";
import { Workspace } from "./Workspace";

/** Reads and saves the shared preferred language through the file service. */
const languageTransport: LanguageTransport = {
  read: (url) => fetch(url, { credentials: "same-origin" }),
  write: (url, body) =>
    fetch(url, {
      method: "PUT",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }),
};

/** Applies shared theme and language to one standalone ZFS route. */
export const App = (): ReactElement => {
  const segment = window.location.pathname.split("/").filter(Boolean).at(-1);
  const parsed = viewSchema.safeParse(segment);
  return (
    <SharedThemeProvider>
      <LanguageProvider userId="session" transport={languageTransport}>
        <Workspace view={parsed.success ? parsed.data : "pools"} />
      </LanguageProvider>
    </SharedThemeProvider>
  );
};
