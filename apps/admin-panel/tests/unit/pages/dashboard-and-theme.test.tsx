import { App } from "@app/App";
import { RbacContext } from "@contexts/rbac-context";
import { ThemeManagerContext } from "@contexts/theme-manager-context";
import type { RbacContextValue } from "@dto/rbac/rbac";
import {
  buildMonitoringPollingSettingsStorageKey,
  loadMonitoringPollingSettings,
} from "@helpers/monitoring-polling-settings-storage";
import { DashboardPage } from "@pages/DashboardPage";
import { PreferencesApplicationSettingsPage } from "@pages/PreferencesApplicationSettingsPage";
import { PreferencesLandingPage } from "@pages/PreferencesLandingPage";
import { PreferencesMonitoringSettingsPage } from "@pages/PreferencesMonitoringSettingsPage";
import { PreferencesProcessesPollingSettingsPage } from "@pages/PreferencesProcessesPollingSettingsPage";
import { PreferencesProfilePage } from "@pages/PreferencesProfilePage";
import { PreferencesThemeSettingsPage } from "@pages/PreferencesThemeSettingsPage";
import { SystemLandingPage } from "@pages/SystemLandingPage";
import { SystemPerformanceLandingPage } from "@pages/SystemPerformanceLandingPage";
import { AppProviders } from "@providers/AppProviders";
import { AppThemeProvider } from "@providers/AppThemeProvider";
import { QueryProvider } from "@providers/QueryProvider";
import { router } from "@routes/router";
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { renderWithLanguage as render } from "@tests/unit/test-utils/language";
import { selectMuiOption } from "@tests/unit/test-utils/mui";
import { TestProfileBoundary } from "@tests/unit/test-utils/profile-boundary";
import { responseWithJson, responseWithStatus } from "@tests/unit/test-utils/responses";
import { TestMemoryRouter } from "@tests/unit/test-utils/router";
import { renderWithThemeManager } from "@tests/unit/test-utils/theme-manager";
import { createAppTheme, type ThemeSettings, themeRegistry } from "@theme/index";
import { loadThemeSettings } from "@theme/manager/storage";
import { getComponentOverrides } from "@theme/mui/components";
import type { PropsWithChildren, ReactElement } from "react";
import { useState } from "react";

const adminRbac: RbacContextValue = {
  roles: ["admin"],
  scopes: [],
  requireAdmin: () => true,
  requireDocker: () => false,
  requireOperator: () => true,
  requireSecurity: () => true,
};

const categoryLandingPageCases = [
  {
    cardName: "Performance",
    page: <SystemLandingPage />,
  },
  {
    cardName: "Sensors",
    page: <SystemLandingPage />,
  },
  {
    cardName: "Automation",
    page: <SystemLandingPage />,
  },
  {
    cardName: "Processes",
    page: <SystemLandingPage />,
  },
  {
    cardName: "System",
    page: <SystemPerformanceLandingPage />,
  },
  {
    cardName: "Network",
    page: <SystemPerformanceLandingPage />,
  },
  {
    cardName: "Disk",
    page: <SystemPerformanceLandingPage />,
  },
  {
    cardName: "ZFS",
    page: <SystemPerformanceLandingPage />,
  },
  {
    cardName: "User profile",
    page: <PreferencesLandingPage />,
  },
  {
    cardName: "Application settings",
    page: <PreferencesLandingPage />,
  },
  {
    cardName: "Theme",
    page: <PreferencesApplicationSettingsPage />,
  },
  {
    cardName: "Monitoring",
    page: <PreferencesApplicationSettingsPage />,
  },
];

describe("dashboard page", () => {
  test("shows six resize handles when resize is selected", () => {
    const { container } = renderWithThemeManager(
      <TestMemoryRouter>
        <QueryProvider>
          <DashboardPage />
        </QueryProvider>
      </TestMemoryRouter>,
    );

    fireEvent.click(screen.getByTestId("dashboard-edit-button"));
    const [resize] = screen.getAllByRole("button", { name: "Resize widget" });
    if (!resize) throw new Error("Dashboard resize button is missing.");
    fireEvent.click(resize);

    expect(
      container.querySelectorAll('[data-test-class="dashboard-widget-resize-point"]'),
    ).toHaveLength(6);
  });

  test.each([
    { kind: "cpu" },
    { kind: "ram" },
    { kind: "swap" },
    { kind: "zfs-io" },
    { kind: "zfs-errors" },
  ])("renders the default $kind dashboard widget", ({ kind }) => {
    const { container } = renderWithThemeManager(
      <TestMemoryRouter>
        <QueryProvider>
          <DashboardPage />
        </QueryProvider>
      </TestMemoryRouter>,
    );

    expect(
      container.querySelector(`[data-test-class="dashboard-widget"][data-test-name="${kind}"]`),
    ).toBeInTheDocument();
  });
});

describe("category landing pages", () => {
  test.each(categoryLandingPageCases)("renders $cardName category card", ({ cardName, page }) => {
    render(
      <RbacContext.Provider value={adminRbac}>
        <TestMemoryRouter>{page}</TestMemoryRouter>
      </RbacContext.Provider>,
    );

    expect(screen.getAllByRole("heading", { name: cardName }).length).toBeGreaterThan(0);
  });

  test.each([
    { title: "Performance", path: "/system/performance" },
    { title: "Services", path: "/system/services" },
  ])("renders the $title card as a full-card link", ({ title, path }) => {
    render(
      <RbacContext.Provider value={adminRbac}>
        <TestMemoryRouter>
          <SystemLandingPage />
        </TestMemoryRouter>
      </RbacContext.Provider>,
    );

    expect(screen.getByRole("link", { name: new RegExp(`^${title}`) })).toHaveAttribute(
      "href",
      path,
    );
  });

  test("keeps Containers outside the System landing page", () => {
    render(
      <RbacContext.Provider value={{ ...adminRbac, requireDocker: () => true }}>
        <TestMemoryRouter>
          <SystemLandingPage />
        </TestMemoryRouter>
      </RbacContext.Provider>,
    );

    expect(screen.queryByRole("link", { name: /Containers/ })).not.toBeInTheDocument();
  });

  test("hides system automation from non-administrators", () => {
    render(
      <RbacContext.Provider value={{ ...adminRbac, roles: [], requireAdmin: () => false }}>
        <TestMemoryRouter>
          <SystemLandingPage />
        </TestMemoryRouter>
      </RbacContext.Provider>,
    );

    expect(screen.queryByRole("link", { name: /Automation/ })).not.toBeInTheDocument();
  });
});

describe("preferences page rendering", () => {
  test("renders the profile preferences page", () => {
    renderWithThemeManager(<PreferencesProfilePage />);

    expect(screen.getByRole("heading", { name: "User profile" })).toBeInTheDocument();
  });

  test("links account security from preferences", () => {
    renderWithThemeManager(
      <TestMemoryRouter>
        <PreferencesLandingPage />
      </TestMemoryRouter>,
    );

    expect(screen.getByRole("link", { name: /Security/ })).toHaveAttribute(
      "href",
      "/preferences/security",
    );
  });

  test("renders the application settings preferences page", () => {
    renderWithThemeManager(
      <TestMemoryRouter>
        <PreferencesApplicationSettingsPage />
      </TestMemoryRouter>,
    );

    expect(screen.getByRole("heading", { name: "Application settings" })).toBeInTheDocument();
  });

  test("renders the dedicated theme settings page", () => {
    renderWithThemeManager(<PreferencesThemeSettingsPage />);

    expect(screen.getByRole("heading", { name: "Theme" })).toBeInTheDocument();
  });
});

describe("theme settings persistence", () => {
  test("persists changed theme settings on apply", () => {
    window.localStorage.clear();
    render(
      <StatefulThemeManagerProvider>
        <PreferencesThemeSettingsPage />
      </StatefulThemeManagerProvider>,
    );

    selectMuiOption("Theme source", "OS");
    fireEvent.click(screen.getByRole("button", { name: "Apply" }));

    expect(loadThemeSettings().source).toBe("os");
  });
});

test("persists changed monitoring settings for one resource scope on apply", () => {
  window.localStorage.clear();

  render(
    <TestProfileBoundary>
      <TestMemoryRouter>
        <PreferencesMonitoringSettingsPage />
      </TestMemoryRouter>
    </TestProfileBoundary>,
  );

  const systemMetricsCard = screen.getByTestId("monitoring-settings-card-system-metrics");

  fireEvent.mouseDown(within(systemMetricsCard).getByRole("combobox", { name: "Polling mode" }));
  fireEvent.click(screen.getByRole("option", { name: "History" }));
  fireEvent.change(
    within(systemMetricsCard).getByRole("spinbutton", { name: "History interval (ms)" }),
    {
      target: { value: "20000" },
    },
  );
  fireEvent.click(screen.getByTestId("monitoring-settings-apply-button-system-metrics"));

  expect(loadMonitoringPollingSettings("system-metrics")).toEqual({
    historyIntervalMs: 20000,
    historyResetGapMs: 10000,
    maxRecords: 180,
    mode: "history",
    snapshotIntervalMs: 1000,
  });
  expect(
    window.localStorage.getItem(buildMonitoringPollingSettingsStorageKey("zfs-metrics")),
  ).toBeNull();
});

test("persists changed processes polling settings using interval-only cards", () => {
  window.localStorage.clear();

  render(
    <TestProfileBoundary>
      <TestMemoryRouter>
        <PreferencesProcessesPollingSettingsPage />
      </TestMemoryRouter>
    </TestProfileBoundary>,
  );

  fireEvent.change(
    within(screen.getByTestId("monitoring-settings-card-service-metrics")).getByRole("spinbutton", {
      name: "Snapshot interval (ms)",
    }),
    {
      target: { value: "18000" },
    },
  );
  fireEvent.click(screen.getByTestId("monitoring-settings-apply-button-service-metrics"));

  expect(loadMonitoringPollingSettings("service-metrics")).toEqual({
    historyIntervalMs: 1,
    historyResetGapMs: 1,
    maxRecords: 1,
    mode: "snapshot",
    snapshotIntervalMs: 18000,
  });
});

test("renders process and service polling defaults on the dedicated processes page", () => {
  window.localStorage.clear();

  render(
    <TestProfileBoundary>
      <TestMemoryRouter>
        <PreferencesProcessesPollingSettingsPage />
      </TestMemoryRouter>
    </TestProfileBoundary>,
  );

  expect(
    within(screen.getByTestId("monitoring-settings-card-process-metrics")).getByRole("spinbutton", {
      name: "Snapshot interval (ms)",
    }),
  ).toHaveValue(5000);
  expect(
    within(screen.getByTestId("monitoring-settings-card-service-metrics")).getByRole("spinbutton", {
      name: "Snapshot interval (ms)",
    }),
  ).toHaveValue(15000);
});

test("renders persisted monitoring polling modes in the correct resource cards", () => {
  window.localStorage.clear();
  window.localStorage.setItem(
    buildMonitoringPollingSettingsStorageKey("system-metrics"),
    JSON.stringify({
      historyIntervalMs: 20000,
      historyResetGapMs: 10000,
      maxRecords: 180,
      mode: "history",
      snapshotIntervalMs: 1000,
    }),
  );
  window.localStorage.setItem(
    buildMonitoringPollingSettingsStorageKey("network-metrics"),
    JSON.stringify({
      historyIntervalMs: 15000,
      historyResetGapMs: 10000,
      maxRecords: 180,
      mode: "snapshot",
      snapshotIntervalMs: 1000,
    }),
  );

  render(
    <TestProfileBoundary>
      <TestMemoryRouter>
        <PreferencesMonitoringSettingsPage />
      </TestMemoryRouter>
    </TestProfileBoundary>,
  );

  expect(
    within(screen.getByTestId("monitoring-settings-card-system-metrics")).getByRole("combobox", {
      name: "Polling mode",
    }),
  ).toHaveTextContent("History");
  expect(
    within(screen.getByTestId("monitoring-settings-card-network-metrics")).getByRole("combobox", {
      name: "Polling mode",
    }),
  ).toHaveTextContent("Snapshot");
});

describe("theme creation", () => {
  test("creates light and dark app themes from the registry", () => {
    const lightTheme = createAppTheme("default", "light");
    const darkTheme = createAppTheme("default", "dark");

    expect(themeRegistry.default.light.palette?.mode).toBe("light");
    expect(lightTheme.palette.mode).toBe("light");
    expect(darkTheme.palette.mode).toBe("dark");
    expect(lightTheme.components?.MuiButton?.defaultProps?.disableElevation).toBe(true);
  });

  test("provides component overrides for Material UI", () => {
    const overrides = getComponentOverrides();

    expect(overrides?.MuiContainer?.defaultProps?.maxWidth).toBe("lg");
    expect(overrides?.MuiPaper?.defaultProps?.variant).toBe("outlined");
  });
});

// biome-ignore lint/complexity/noExcessiveLinesPerFunction: these app-shell checks share the router navigation stub and cleanup.
describe("application providers", () => {
  beforeEach(() => {
    vi.spyOn(router, "navigate").mockResolvedValue(undefined);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  test("renders children inside the full provider stack", () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(responseWithStatus(401)));

    render(
      <AppProviders>
        <span>Provider child</span>
      </AppProviders>,
    );

    expect(screen.getByText("Provider child")).toBeInTheDocument();
  });

  test("renders children inside the MUI theme provider", () => {
    renderWithThemeManager(
      <AppThemeProvider>
        <span>Themed child</span>
      </AppThemeProvider>,
    );

    expect(screen.getByText("Themed child")).toBeInTheDocument();
  });

  test("the app shell redirects anonymous sessions to login", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(responseWithStatus(401)));

    await act(async () => {
      render(<App />);
    });

    await waitFor(() =>
      expect(router.navigate).toHaveBeenCalledWith(
        expect.objectContaining({ pathname: "/login" }),
        expect.objectContaining({ replace: true, state: { from: "/" } }),
      ),
    );
  });

  test("renders dashboard from the app shell for authenticated sessions", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(responseWithJson(200, authenticatedMeBody)));

    await act(async () => {
      render(<App />);
    });

    expect(await screen.findByRole("heading", { name: "LiteNAS operations" })).toBeInTheDocument();
  });

  test("renders authenticated user menu from the app shell", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(responseWithJson(200, authenticatedMeBody)));

    await act(async () => {
      render(<App />);
    });

    fireEvent.click(await screen.findByRole("button", { name: "User menu" }));

    expect(screen.getByRole("menuitem", { name: "User profile" })).toBeInTheDocument();
    expect(screen.getByRole("menuitem", { name: "Application settings" })).toBeInTheDocument();
    expect(screen.getByRole("menuitem", { name: "Logout" })).toBeInTheDocument();
  });

  test("switches desktop sidebar mode from the app shell", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(responseWithJson(200, authenticatedMeBody)));

    await act(async () => {
      render(<App />);
    });

    fireEvent.click(await screen.findByRole("button", { name: "Collapse sidebar" }));

    expect(screen.getByRole("button", { name: "Expand sidebar" })).toBeInTheDocument();
  });
});

/**
 * Current-user response for an authenticated app-shell render.
 */
const authenticatedMeBody = {
  data: {
    authenticated: true,
    auth_type: "password",
    roles: ["admin"],
    scopes: ["admin"],
    user: {
      id: "admin-id",
      login: "admin",
      full_name: "Admin User",
    },
  },
};

/**
 * Stateful theme manager provider used by preferences persistence tests.
 */
const StatefulThemeManagerProvider = ({ children }: PropsWithChildren): ReactElement => {
  const [settings, setSettings] = useState<ThemeSettings>({
    mode: "dark",
    source: "user",
    templateName: "default",
  });

  return (
    <ThemeManagerContext.Provider
      value={{
        availableTemplates: ["default"],
        mode: settings.mode,
        resolvedMode: settings.mode,
        resolvedTemplateName: settings.templateName,
        setMode: (mode) => {
          setSettings((currentSettings) => ({ ...currentSettings, mode }));
        },
        setSettings,
        setSource: (source) => {
          setSettings((currentSettings) => ({ ...currentSettings, source }));
        },
        setTemplateName: (templateName) => {
          setSettings((currentSettings) => ({ ...currentSettings, templateName }));
        },
        source: settings.source,
        templateName: settings.templateName,
      }}
    >
      <TestProfileBoundary>{children}</TestProfileBoundary>
    </ThemeManagerContext.Provider>
  );
};
