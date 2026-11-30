import { useApi } from "@hooks/useApi";
import { useRbac } from "@hooks/useRbac";
import { ServiceMonitoringPage } from "@pages/ServiceMonitoringPage";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { renderWithLanguage } from "@tests/unit/test-utils/language";

vi.mock("@hooks/useApi");
vi.mock("@hooks/useRbac");

const inventory = {
  success: true,
  timestamp: "2026-10-31T00:00:00Z",
  data: [
    {
      name: "ssh.service",
      load_state: "loaded",
      active_state: "active",
      sub_state: "running",
      description: "OpenSSH server",
      enabled_state: "enabled",
    },
    {
      name: "cron.service",
      load_state: "loaded",
      active_state: "active",
      sub_state: "running",
      description: "Regular background program processing daemon",
      enabled_state: "enabled",
    },
  ],
};

const targets = {
  success: true,
  timestamp: "2026-10-31T00:00:00Z",
  data: [
    {
      unit: "ssh.service",
      desired_state: "running",
      expected_enablement: "enabled",
      recover: true,
    },
  ],
};

const get = vi.fn((path: string) => ({
  execute: async () => {
    const body = path === "/api/services" ? inventory : targets;
    return new Response(JSON.stringify(body), { status: 200 });
  },
}));

const put = vi.fn(() => ({
  execute: async () =>
    new Response(
      JSON.stringify({
        success: true,
        timestamp: "2026-10-31T00:00:00Z",
        completed: true,
      }),
      { status: 200 },
    ),
}));

/** Mounts service monitoring with an administrator and mocked management API. */
const renderPage = (allowed = true): void => {
  vi.mocked(useRbac).mockReturnValue({
    requireAdmin: () => allowed,
    requireDocker: () => false,
    requireOperator: () => false,
    requireSecurity: () => false,
    roles: [],
    scopes: [],
  });
  vi.mocked(useApi).mockReturnValue({ get, put } as unknown as ReturnType<typeof useApi>);
  renderWithLanguage(<ServiceMonitoringPage />);
};

beforeEach(() => {
  get.mockClear();
  put.mockClear();
});

describe("ServiceMonitoringPage access and inventory", () => {
  test("does not load the service inventory without administrator access", () => {
    renderPage(false);
    expect(get).not.toHaveBeenCalled();
  });

  test("excludes services already monitored from the searchable picker", async () => {
    renderPage();
    expect(await screen.findByText("ssh.service")).toBeInTheDocument();
    fireEvent.keyDown(screen.getByRole("combobox", { name: "Service" }), { key: "ArrowDown" });
    expect(await screen.findByRole("option", { name: /cron\.service/ })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: /ssh\.service/ })).not.toBeInTheDocument();
  });
});

describe("ServiceMonitoringPage target policies", () => {
  test("requires explicit desired state and recovery choices before adding a service", async () => {
    renderPage();
    const addButton = await screen.findByTestId("watchdog-add-service");
    expect(addButton).toBeDisabled();
    fireEvent.keyDown(screen.getByRole("combobox", { name: "Service" }), { key: "ArrowDown" });
    fireEvent.click(await screen.findByRole("option", { name: /cron\.service/ }));
    expect(addButton).toBeDisabled();
    fireEvent.mouseDown(within(screen.getByTestId("watchdog-add-state")).getByRole("combobox"));
    fireEvent.click(await screen.findByRole("option", { name: "Stopped" }));
    expect(addButton).toBeDisabled();
    fireEvent.mouseDown(within(screen.getByTestId("watchdog-add-recovery")).getByRole("combobox"));
    fireEvent.click(await screen.findByRole("option", { name: /Disabled/ }));
    expect(addButton).toBeEnabled();
  });

  test("applies the complete policy through the restart-backed endpoint", async () => {
    renderPage();
    await screen.findByText("ssh.service");
    fireEvent.mouseDown(
      within(screen.getByTestId("watchdog-target-state-ssh.service")).getByRole("combobox"),
    );
    fireEvent.click(await screen.findByRole("option", { name: "Stopped" }));
    fireEvent.click(screen.getByTestId("watchdog-apply"));
    await waitFor(() =>
      expect(put).toHaveBeenCalledWith("/api/services/watchdog", {
        targets: [
          {
            unit: "ssh.service",
            desired_state: "stopped",
            expected_enablement: "enabled",
            recover: true,
          },
        ],
      }),
    );
    expect(
      await screen.findByText("Monitoring policy saved and Watchdog restarted."),
    ).toBeInTheDocument();
  });
});
