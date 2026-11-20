// Requirements: security-automation/IR-001, operational-safety-automation/IR-001.
import { useRbac } from "@hooks/useRbac";
import { AutomationPage } from "@pages/AutomationPage";
import { OperationalSafetyAutomationPage } from "@pages/OperationalSafetyAutomationPage";
import { screen } from "@testing-library/react";
import { renderWithLanguage } from "@tests/unit/test-utils/language";

vi.mock("@hooks/useRbac");

/** Sets the host roles exposed through the Admin Panel RBAC hook. */
const setRoles = (security: boolean, admin: boolean): void => {
  vi.mocked(useRbac).mockReturnValue({
    requireSecurity: () => security,
    requireAdmin: () => admin,
  } as ReturnType<typeof useRbac>);
};

test("Security Automation embeds the standalone security view", () => {
  setRoles(true, false);
  renderWithLanguage(<AutomationPage />);
  expect(screen.getByTestId("security-automation-frame")).toHaveAttribute(
    "src",
    "/apps/automation/security/",
  );
});

test("Security Automation hides its iframe without security access", () => {
  setRoles(false, false);
  renderWithLanguage(<AutomationPage />);
  expect(screen.queryByTestId("security-automation-frame")).not.toBeInTheDocument();
});

test("Operational Automation embeds the standalone operational view", () => {
  setRoles(true, true);
  renderWithLanguage(<OperationalSafetyAutomationPage />);
  expect(screen.getByTestId("operational-automation-frame")).toHaveAttribute(
    "src",
    "/apps/automation/operational/",
  );
});

test("Operational Automation hides its iframe without admin access", () => {
  setRoles(true, false);
  renderWithLanguage(<OperationalSafetyAutomationPage />);
  expect(screen.queryByTestId("operational-automation-frame")).not.toBeInTheDocument();
});

test.each([
  ["security", AutomationPage],
  ["operational", OperationalSafetyAutomationPage],
])("embedded %s automation leaves the visible heading to its standalone app", (_, Page) => {
  setRoles(true, true);
  renderWithLanguage(<Page />);
  expect(screen.queryByRole("heading")).not.toBeInTheDocument();
});
