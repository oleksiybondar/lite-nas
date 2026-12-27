import {
  LanguageProvider,
  LanguageSelector,
  type LanguageTransport,
  useLanguage,
} from "@lite-nas/language";
import { SharedThemeProvider } from "@lite-nas/theme/SharedThemeProvider";
import { Alert, Box, CircularProgress, Stack, Typography } from "@mui/material";
import { type ReactElement, useEffect, useState } from "react";
import { canManageUSBGuard } from "./api";
import { USBDevicesPageContent } from "./USBDevicesPageContent";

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

/** Owns the standalone USBGuard authorization and device workflow. */
const USBGuardPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  const [access, setAccess] = useState<"checking" | "allowed" | "denied" | "error">("checking");
  useEffect(() => {
    void canManageUSBGuard()
      .then((allowed) => setAccess(allowed ? "allowed" : "denied"))
      .catch(() => setAccess("error"));
  }, []);
  return (
    <Stack spacing={2} sx={{ p: 2 }} data-testid="usbguard-app">
      <Box sx={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 2 }}>
        <Typography component="h1" variant="h4">
          {getLabel("navigation.USBDevices")}
        </Typography>
        <LanguageSelector />
      </Box>
      {access === "checking" && <CircularProgress aria-label={getLabel("common.loading")} />}
      {access === "denied" && <Alert severity="error">{getLabel("securityApps.forbidden")}</Alert>}
      {access === "error" && <Alert severity="error">{getLabel("securityApps.loadFailed")}</Alert>}
      {access === "allowed" && <USBDevicesPageContent />}
    </Stack>
  );
};

/** Provides the standalone USBGuard UI with shared language preferences. */
export const App = (): ReactElement => (
  <SharedThemeProvider>
    <LanguageProvider userId="session" transport={languageTransport}>
      <USBGuardPage />
    </LanguageProvider>
  </SharedThemeProvider>
);
