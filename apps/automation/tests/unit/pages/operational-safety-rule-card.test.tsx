import { OperationalSafetyRuleCard } from "@pages/OperationalSafetyAutomationPage/index";
import { fireEvent, screen } from "@testing-library/react";
import { renderWithLanguage } from "@tests/unit/test-utils/language";

/** Renders one rule with operator guidance supplied by its configuration. */
const renderRule = (): void => {
  renderWithLanguage(
    <OperationalSafetyRuleCard
      rule={{
        id: "cpu_warning",
        name: "Warning cap",
        description: "Protects this host from overheating.",
        explanation: "The warning sensor starts this stage.",
        mitigation: "Check the host, then use `sudo cpupower frequency-set --max 1900MHz`.",
        enabled: true,
        configured_enabled: true,
        output_id_prefix: "opswarn",
        cooldown: "15m",
        active_khz: 1900000,
        normal_khz: 2100000,
      }}
      onSetEnabled={vi.fn()}
      onForceCap={vi.fn()}
    />,
  );
};

test("shows the configured description on the rule card", () => {
  renderRule();
  expect(screen.getByText("Protects this host from overheating.")).toBeInTheDocument();
});

test("shows the configured mitigation in rule details", () => {
  renderRule();
  fireEvent.click(screen.getByRole("button", { name: "Rule details" }));
  expect(
    screen.getByText("Check the host, then use `sudo cpupower frequency-set --max 1900MHz`."),
  ).toBeInTheDocument();
});
