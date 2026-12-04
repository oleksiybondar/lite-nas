import { LanguageProvider, type LanguageTransport, useLanguage } from "@lite-nas/language";
import { SharedThemeProvider } from "@lite-nas/theme/SharedThemeProvider";
import { useEffect } from "react";
import { createRoot } from "react-dom/client";
import { ManagementPage } from "./ManagementPage";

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

/** Applies the shared locale and theme to the standalone management page. */
function App() {
  const { getLabel, language } = useLanguage();
  useEffect(() => {
    document.documentElement.lang = language;
    document.title = getLabel("networkManagement.title");
  }, [getLabel, language]);
  return <ManagementPage />;
}

const root = document.getElementById("root");
if (!root) throw new Error("Missing root element");
createRoot(root).render(
  <SharedThemeProvider>
    <LanguageProvider userId="session" transport={languageTransport}>
      <App />
    </LanguageProvider>
  </SharedThemeProvider>,
);
