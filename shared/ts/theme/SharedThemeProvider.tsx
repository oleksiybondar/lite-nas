import { loadLocalSharedUi, sharedUiStorageKey } from "@lite-nas/profile";
import { CssBaseline, useMediaQuery } from "@mui/material";
import { ThemeProvider } from "@mui/material/styles";
import type { PropsWithChildren, ReactElement } from "react";
import { useEffect, useState } from "react";
import { resolveThemeSettings } from "./manager/resolveThemeSettings";
import {
  defaultThemeSettings,
  loadThemeSettings,
  themeSettingsStorageKey,
} from "./manager/storage";
import { createAppTheme } from "./mui/createAppTheme";
import type { ThemeMode, ThemeSettings } from "./types";

/** Reads the admin theme, falling back to the shared UI mode when no app theme is stored. */
export const loadSharedThemeSettings = (): ThemeSettings => {
  if (typeof window === "undefined") return defaultThemeSettings;
  if (window.localStorage.getItem(themeSettingsStorageKey) !== null) return loadThemeSettings();
  const mode = loadLocalSharedUi()?.preferredMode;
  return mode ? { ...defaultThemeSettings, mode, source: "user" } : defaultThemeSettings;
};

const frameThemeAttribute = "data-lite-nas-theme";

/** Reads the embedding page's resolved mode when it provides one. */
function readFrameMode(): ThemeMode | undefined {
  if (typeof window === "undefined") return undefined;
  const mode = window.frameElement?.getAttribute(frameThemeAttribute);
  return mode === "dark" || mode === "light" ? mode : undefined;
}

/** Follows the parent frame's active theme without reloading the embedded app. */
function useFrameMode(): ThemeMode | undefined {
  const [mode, setMode] = useState(readFrameMode);
  useEffect(() => {
    const frame = window.frameElement;
    if (!frame) return;
    const update = (): void => setMode(readFrameMode());
    const observer = new MutationObserver(update);
    observer.observe(frame, { attributes: true, attributeFilter: [frameThemeAttribute] });
    update();
    return () => observer.disconnect();
  }, []);
  return mode;
}

/** Gives a same-origin standalone app the admin panel's theme and live preference changes. */
export const SharedThemeProvider = ({ children }: PropsWithChildren): ReactElement => {
  const frameMode = useFrameMode();
  const prefersDark = useMediaQuery("(prefers-color-scheme: dark)");
  const [settings, setSettings] = useState(loadSharedThemeSettings);

  useEffect(() => {
    const onStorage = (event: StorageEvent): void => {
      if (event.key === themeSettingsStorageKey || event.key === sharedUiStorageKey) {
        setSettings(loadSharedThemeSettings());
      }
    };
    window.addEventListener("storage", onStorage);
    return () => window.removeEventListener("storage", onStorage);
  }, []);

  const { mode, templateName } = resolveThemeSettings(settings, prefersDark ? "dark" : "light");
  return (
    <ThemeProvider theme={createAppTheme(templateName, frameMode ?? mode)}>
      <CssBaseline />
      {children}
    </ThemeProvider>
  );
};
