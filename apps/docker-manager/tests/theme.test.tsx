import { themeSettingsStorageKey } from "@lite-nas/theme/manager/storage";
import { SharedThemeProvider } from "@lite-nas/theme/SharedThemeProvider";
import { useTheme } from "@mui/material/styles";
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

/** Exposes the active MUI mode used by the embedded Docker app. */
const ThemeModeProbe = () => <span data-testid="theme-mode">{useTheme().palette.mode}</span>;

afterEach(() => {
  cleanup();
  localStorage.removeItem(themeSettingsStorageKey);
});

// Requirements: docker-manager/IR-003.
test("embedded theme starts with the admin panel's saved mode", () => {
  localStorage.setItem(
    themeSettingsStorageKey,
    JSON.stringify({ source: "user", mode: "light", templateName: "default" }),
  );
  render(
    <SharedThemeProvider>
      <ThemeModeProbe />
    </SharedThemeProvider>,
  );
  expect(screen.getByTestId("theme-mode")).toHaveTextContent("light");
});

// Requirements: docker-manager/IR-003.
test("embedded theme follows later changes in the parent document", () => {
  render(
    <SharedThemeProvider>
      <ThemeModeProbe />
    </SharedThemeProvider>,
  );
  act(() => {
    localStorage.setItem(
      themeSettingsStorageKey,
      JSON.stringify({ source: "user", mode: "light", templateName: "default" }),
    );
    window.dispatchEvent(new StorageEvent("storage", { key: themeSettingsStorageKey }));
  });
  expect(screen.getByTestId("theme-mode")).toHaveTextContent("light");
});
