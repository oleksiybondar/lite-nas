import { LanguageProvider, type LanguageTransport } from "@lite-nas/language";
import { SharedThemeProvider } from "@lite-nas/theme/SharedThemeProvider";
import type { ReactElement } from "react";
import { DockerManagerProvider } from "./DockerManagerContext";
import { DockerManagerPage } from "./DockerManagerPage";
import { dockerViewSchema } from "./schemas";

/** Reads and saves the shared language preference through the file service. */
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

/** Applies the parent theme and selects one inventory page from the iframe path. */
export const App = (): ReactElement => {
  const segment = window.location.pathname.split("/").filter(Boolean).at(-1);
  const selected = dockerViewSchema.safeParse(segment);
  const view = selected.success ? selected.data : "containers";
  return (
    <SharedThemeProvider>
      <LanguageProvider userId="session" transport={languageTransport}>
        <DockerManagerProvider view={view}>
          <DockerManagerPage view={view} />
        </DockerManagerProvider>
      </LanguageProvider>
    </SharedThemeProvider>
  );
};
