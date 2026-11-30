import {
  LanguageProvider,
  LanguageSelector,
  type LanguageTransport,
  useLanguage,
} from "@lite-nas/language";
import { SharedThemeProvider } from "@lite-nas/theme/SharedThemeProvider";
import { Alert, Box, Stack, Typography } from "@mui/material";
import { AutomationPage } from "@pages/AutomationPage";
import { OperationalSafetyAutomationPage } from "@pages/OperationalSafetyAutomationPage";
import { AutomationProvider } from "@providers/AutomationProvider";
import { OperationalSafetyAutomationProvider } from "@providers/OperationalSafetyAutomationProvider";
import { type ReactElement, useEffect, useState } from "react";
import { z } from "zod";

const principalSchema = z.object({
  success: z.literal(true),
  data: z.object({ authenticated: z.literal(true), roles: z.array(z.string()) }),
});
const viewSchema = z.enum(["security", "operational"]);

/** Reads the host roles granted to this browser session. */
const readRoles = async (): Promise<string[]> => {
  let response = await fetch("/api/auth/me", { credentials: "include" });
  if (response.status === 401) {
    const refreshed = await fetch("/api/auth/refresh", { method: "POST", credentials: "include" });
    if (refreshed.ok) response = await fetch("/api/auth/me", { credentials: "include" });
  }
  if (!response.ok) return [];
  return principalSchema.parse(await response.json()).data.roles;
};

/** Persists language selection in the shared browser profile. */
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

/** Checks the role required by the selected Automation workflow. */
const mayManage = (roles: readonly string[], operational: boolean): boolean => {
  const administrator = roles.includes("admin") || roles.includes("sudo");
  return administrator || (!operational && roles.includes("lite-nas-security"));
};

/** Selects a localized status message for the current access result. */
const accessLabel = (
  validView: boolean,
  operational: boolean,
  access: "checking" | "allowed" | "denied" | "error",
): string => {
  const labels = {
    checking: "common.loading",
    allowed: "",
    denied: operational ? "automationApp.adminRequired" : "securityApps.forbidden",
    error: "automationApp.accessFailed",
  };
  return validView ? labels[access] : "automationApp.unknownView";
};

/** Mounts the authorized workflow for the selected Automation view. */
const AutomationWorkflow = ({ operational }: { operational: boolean }): ReactElement =>
  operational ? (
    <OperationalSafetyAutomationProvider>
      <OperationalSafetyAutomationPage />
    </OperationalSafetyAutomationProvider>
  ) : (
    <AutomationProvider>
      <AutomationPage />
    </AutomationProvider>
  );

/** Selects one Automation workflow and gates it by its existing role rule. */
const AutomationAppContent = (): ReactElement => {
  const { getLabel } = useLanguage();
  const view = viewSchema.safeParse(
    window.location.pathname.replace(/\/$/, "").replace("/apps/automation/", ""),
  );
  const operational = view.success && view.data === "operational";
  const title = getLabel(operational ? "admin.operationalSafety.title" : "navigation.Automation");
  const [access, setAccess] = useState<"checking" | "allowed" | "denied" | "error">("checking");
  useEffect(() => {
    if (!view.success) return;
    void readRoles()
      .then((roles) => setAccess(mayManage(roles, operational) ? "allowed" : "denied"))
      .catch(() => setAccess("error"));
  }, [operational, view.success]);
  const status = accessLabel(view.success, operational, access);
  return (
    <Stack spacing={2} sx={{ p: 2 }} data-testid="automation-app">
      <Box sx={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 2 }}>
        <Typography variant="h4">{title}</Typography>
        <LanguageSelector />
      </Box>
      {status && (
        <Alert severity={access === "checking" ? "info" : "error"}>{getLabel(status)}</Alert>
      )}
      {view.success && access === "allowed" && <AutomationWorkflow operational={operational} />}
    </Stack>
  );
};

/** Standalone Automation app served at the shared Nginx mount. */
export const App = (): ReactElement => (
  <SharedThemeProvider>
    <LanguageProvider userId="session" transport={languageTransport}>
      <AutomationAppContent />
    </LanguageProvider>
  </SharedThemeProvider>
);
