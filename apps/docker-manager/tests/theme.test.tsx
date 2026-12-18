import { TopologyCanvas } from "@lite-nas/network-topology";
import { themeSettingsStorageKey } from "@lite-nas/theme/manager/storage";
import { SharedThemeProvider } from "@lite-nas/theme/SharedThemeProvider";
import { useTheme } from "@mui/material/styles";
import { act, cleanup, render, screen } from "@testing-library/react";
import { useRef } from "react";
import { afterEach, expect, test, vi } from "vitest";

/** Exposes the active MUI mode used by the embedded Docker app. */
const ThemeModeProbe = () => <span data-testid="theme-mode">{useTheme().palette.mode}</span>;

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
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

/** Renders a minimal canvas inside the same theme provider as the Docker app. */
function CanvasProbe() {
  const diagram = useRef<SVGSVGElement>(null);
  return (
    <TopologyCanvas
      diagram={diagram}
      title="Test topology"
      graph={{
        width: 300,
        height: 200,
        nodes: [{ id: "host", name: "Docker host", kind: "host", at: [150, 45] }],
        links: [],
      }}
    />
  );
}

test("topology redraws its SVG colors after the parent theme changes", () => {
  function setMode(mode: "light" | "dark") {
    localStorage.setItem(
      themeSettingsStorageKey,
      JSON.stringify({ source: "user", mode, templateName: "default" }),
    );
  }
  setMode("light");
  render(
    <SharedThemeProvider>
      <CanvasProbe />
    </SharedThemeProvider>,
  );
  const canvas = screen.getByTestId("docker-topology-canvas");
  const background = canvas.querySelector("rect");
  const label = screen.getByText("Docker host", { selector: "text" });
  expect(background).toHaveAttribute("fill", "#f7f8fc");
  expect(label).toHaveAttribute("fill", "#111827");
  act(() => {
    setMode("dark");
    window.dispatchEvent(new StorageEvent("storage", { key: themeSettingsStorageKey }));
  });
  expect(background).toHaveAttribute("fill", "#111827");
  expect(label).toHaveAttribute("fill", "#f9fafb");
});

/** Renders a network connection for theme-sensitive wire color checks. */
function NetworkCanvas() {
  const diagram = useRef<SVGSVGElement>(null);
  return (
    <TopologyCanvas
      diagram={diagram}
      title="Network"
      graph={{
        width: 300,
        height: 200,
        nodes: [
          { id: "bridge", name: "bridge", kind: "router", at: [100, 45] },
          { id: "client", name: "client", kind: "machine", at: [100, 150] },
        ],
        links: [{ from: "bridge", to: "client", network: "bridge" }],
      }}
    />
  );
}

test("topology adjusts network wire colors when the theme changes", () => {
  localStorage.setItem(
    themeSettingsStorageKey,
    JSON.stringify({ source: "user", mode: "light", templateName: "default" }),
  );
  render(
    <SharedThemeProvider>
      <NetworkCanvas />
    </SharedThemeProvider>,
  );
  const wire = screen.getByTestId("docker-topology-canvas").querySelector("polyline");
  expect(wire).toHaveAttribute("stroke", "hsl(0, 75%, 28%)");
  act(() => {
    localStorage.setItem(
      themeSettingsStorageKey,
      JSON.stringify({ source: "user", mode: "dark", templateName: "default" }),
    );
    window.dispatchEvent(new StorageEvent("storage", { key: themeSettingsStorageKey }));
  });
  expect(wire).toHaveAttribute("stroke", "hsl(0, 75%, 70%)");
});

test("the canvas follows the resolved iframe theme even when browser storage disagrees", async () => {
  localStorage.setItem(
    themeSettingsStorageKey,
    JSON.stringify({ source: "user", mode: "light", templateName: "default" }),
  );
  const frame = document.createElement("iframe");
  frame.setAttribute("data-lite-nas-theme", "dark");
  vi.spyOn(window, "frameElement", "get").mockReturnValue(frame);

  render(
    <SharedThemeProvider>
      <CanvasProbe />
    </SharedThemeProvider>,
  );
  const background = screen.getByTestId("docker-topology-canvas").querySelector("rect");
  expect(background).toHaveAttribute("fill", "#111827");

  await act(async () => {
    frame.setAttribute("data-lite-nas-theme", "light");
  });
  expect(background).toHaveAttribute("fill", "#f7f8fc");
});
