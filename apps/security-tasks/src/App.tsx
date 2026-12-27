import {
  LanguageProvider,
  LanguageSelector,
  type LanguageTransport,
  useLanguage,
} from "@lite-nas/language";
import { SharedThemeProvider } from "@lite-nas/theme/SharedThemeProvider";
import { Box, Stack, Typography } from "@mui/material";
import { type ReactElement, useEffect, useState } from "react";
import { canManageSecurity } from "./api";
import { SecurityTasksContent } from "./SecurityTasksContent";

/** Reads and saves the shared browser language preference. */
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

/** Owns the standalone security task authorization and selected workflow. */
const SecurityTasksPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  const [access, setAccess] = useState<"checking" | "allowed" | "denied" | "error">("checking");
  useEffect(() => {
    void canManageSecurity()
      .then((allowed) => setAccess(allowed ? "allowed" : "denied"))
      .catch(() => setAccess("error"));
  }, []);
  const antivirus =
    window.location.pathname.endsWith("/antivirus/") ||
    window.location.pathname.endsWith("/antivirus");
  const title = getLabel(antivirus ? "navigation.Antivirus" : "navigation.Integrity");
  return (
    <Stack spacing={2} sx={{ p: 2 }} data-testid="security-tasks-app">
      <Box sx={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 2 }}>
        <Typography component="h1" variant="h4">
          {title}
        </Typography>
        <LanguageSelector />
      </Box>
      <SecurityTasksContent access={access} antivirus={antivirus} />
    </Stack>
  );
};

/** Provides the standalone AIDE and ClamAV UI with shared language preferences. */
export const App = (): ReactElement => (
  <SharedThemeProvider>
    <LanguageProvider userId="session" transport={languageTransport}>
      <SecurityTasksPage />
    </LanguageProvider>
  </SharedThemeProvider>
);
