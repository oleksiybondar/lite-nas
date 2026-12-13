import { LanguageProvider } from "@lite-nas/language";
import { SharedThemeProvider } from "@lite-nas/theme/SharedThemeProvider";
import { createRoot } from "react-dom/client";
import { SnapshotViewer } from "./SnapshotViewer";

const root = document.getElementById("root");
if (!root) throw new Error("Missing topology viewer root");
createRoot(root).render(
  <SharedThemeProvider>
    <LanguageProvider>
      <SnapshotViewer />
    </LanguageProvider>
  </SharedThemeProvider>,
);
