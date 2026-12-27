import {
  LanguageProvider,
  LanguageSelector,
  type LanguageTransport,
  useLanguage,
} from "@lite-nas/language";
import { SharedThemeProvider } from "@lite-nas/theme/SharedThemeProvider";
import { Alert, Box, CircularProgress, Stack } from "@mui/material";
import { type ReactElement, useEffect, useState } from "react";
import { AccountsProvider } from "./AccountsProvider";
import { AccountsWorkspace } from "./AccountsWorkspace";
import { canManageUsers } from "./api";
import { viewSchema } from "./schemas";

/** Reads and saves the shared profile language through File Service. */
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

/** Shows an authorized host account inventory inside the standalone app. */
const UsersManagerPage = (): ReactElement => {
  const { getLabel } = useLanguage();
  const [access, setAccess] = useState<"checking" | "allowed" | "denied">("checking");
  useEffect(() => {
    void canManageUsers()
      .then((allowed) => setAccess(allowed ? "allowed" : "denied"))
      .catch(() => setAccess("denied"));
  }, []);
  const segment = window.location.pathname.split("/").filter(Boolean).at(-1);
  const parsed = viewSchema.safeParse(segment);
  const view = parsed.success ? parsed.data : "overview";
  return (
    <Stack spacing={2} sx={{ p: 2 }} data-testid="users-manager-app">
      <Box>
        <LanguageSelector />
      </Box>
      {access === "checking" && <CircularProgress aria-label={getLabel("accounts.loading")} />}
      {access === "denied" && <Alert severity="error">{getLabel("accounts.forbidden")}</Alert>}
      {access === "allowed" && (
        <AccountsProvider>
          <AccountsWorkspace view={view} />
        </AccountsProvider>
      )}
    </Stack>
  );
};

/** Applies shared language and theme to the standalone account app. */
export const App = (): ReactElement => (
  <SharedThemeProvider>
    <LanguageProvider userId="session" transport={languageTransport}>
      <UsersManagerPage />
    </LanguageProvider>
  </SharedThemeProvider>
);
