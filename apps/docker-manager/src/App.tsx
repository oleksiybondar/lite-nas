import { LanguageProvider, type LanguageTransport } from "@lite-nas/language";
import { CssBaseline } from "@mui/material";
import type { ReactElement } from "react";
import { DockerManagerPage } from "./DockerManagerPage";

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

/** Provides the standalone Docker UI with the shared language preference. */
export const App = (): ReactElement => (
  <LanguageProvider userId="session" transport={languageTransport}>
    <CssBaseline />
    <DockerManagerPage />
  </LanguageProvider>
);
