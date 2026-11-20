import {
  LanguageProvider,
  LanguageSelector,
  type LanguageTransport,
  useLanguage,
} from "@lite-nas/language";
import { SharedThemeProvider } from "@lite-nas/theme/SharedThemeProvider";
import { Alert, Box, Stack, Typography } from "@mui/material";
import { BackupRestorePage } from "@pages/BackupRestorePage";
import { type ReactElement, useEffect, useState } from "react";
import { z } from "zod";

const principalSchema = z.object({
  success: z.literal(true),
  data: z.object({ authenticated: z.literal(true), roles: z.array(z.string()) }),
});

/** Loads the host roles granted to the active browser session. */
const canManageBackups = async (): Promise<boolean> => {
  let response = await fetch("/api/auth/me", { credentials: "include" });
  if (response.status === 401) {
    const refreshed = await fetch("/api/auth/refresh", { method: "POST", credentials: "include" });
    if (refreshed.ok) response = await fetch("/api/auth/me", { credentials: "include" });
  }
  if (!response.ok) return false;
  const roles = principalSchema.parse(await response.json()).data.roles;
  return roles.some((role) => role === "admin" || role === "sudo");
};

/** Persists the selected language through the shared profile document. */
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

/** Gates the standalone workflow before mounting its provider. */
const BackupRestoreAppContent = (): ReactElement => {
  const { getLabel } = useLanguage();
  const [access, setAccess] = useState<"checking" | "allowed" | "denied" | "error">("checking");
  useEffect(() => {
    void canManageBackups()
      .then((allowed) => setAccess(allowed ? "allowed" : "denied"))
      .catch(() => setAccess("error"));
  }, []);
  return (
    <Stack spacing={2} sx={{ p: 2 }} data-testid="backup-restore-app">
      <Box sx={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 2 }}>
        <Typography component="h1" variant="h4">
          {getLabel("admin.backup.title")}
        </Typography>
        <LanguageSelector />
      </Box>
      {access === "checking" && <Typography>{getLabel("common.loading")}</Typography>}
      {access === "denied" && <Alert severity="error">{getLabel("backupApp.forbidden")}</Alert>}
      {access === "error" && <Alert severity="error">{getLabel("backupApp.loadFailed")}</Alert>}
      {access === "allowed" && <BackupRestorePage />}
    </Stack>
  );
};

/** Standalone Backup and Restore application mounted by Nginx. */
export const App = (): ReactElement => (
  <SharedThemeProvider>
    <LanguageProvider userId="session" transport={languageTransport}>
      <BackupRestoreAppContent />
    </LanguageProvider>
  </SharedThemeProvider>
);
