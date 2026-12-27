import { useRbac } from "@hooks/useRbac";
import { AntivirusPage } from "@pages/SecurityTasks/AntivirusPage";
import { IntegrityPage } from "@pages/SecurityTasks/IntegrityPage";
import { USBDevicesPage } from "@pages/USBDevicesPage";
import { screen } from "@testing-library/react";
import { renderWithLanguage as render } from "@tests/unit/test-utils/language";

vi.mock("@hooks/useRbac");

/** Supplies the security role guard used by the embedded routes. */
const stubSecurityAccess = (allowed: boolean): void => {
  vi.mocked(useRbac).mockReturnValue({ requireSecurity: () => allowed } as ReturnType<
    typeof useRbac
  >);
};

// Requirements: security-apps/IR-001, security-apps/IR-002.
test.each([
  ["integrity", IntegrityPage, "/apps/security-tasks/integrity/", "integrity-frame"],
  ["antivirus", AntivirusPage, "/apps/security-tasks/antivirus/", "antivirus-frame"],
  ["usbguard", USBDevicesPage, "/apps/usbguard/", "usbguard-frame"],
])("authorized users see the standalone %s app", (_, Page, source, testid) => {
  stubSecurityAccess(true);
  render(<Page />);
  expect(screen.getByTestId(testid)).toHaveAttribute("src", source);
});

// Requirements: security-apps/IR-001, security-apps/IR-002.
test.each([
  ["integrity", IntegrityPage],
  ["antivirus", AntivirusPage],
  ["usbguard", USBDevicesPage],
])("embedded %s leaves the visible heading to its standalone app", (_, Page) => {
  stubSecurityAccess(true);
  render(<Page />);
  expect(screen.queryByRole("heading")).not.toBeInTheDocument();
});

// Requirements: security-apps/IR-001, security-apps/IR-002.
test.each([
  ["integrity", IntegrityPage, "integrity-frame"],
  ["antivirus", AntivirusPage, "antivirus-frame"],
  ["usbguard", USBDevicesPage, "usbguard-frame"],
])("other users cannot open the embedded %s app", (_, Page, testid) => {
  stubSecurityAccess(false);
  render(<Page />);
  expect(screen.queryByTestId(testid)).not.toBeInTheDocument();
});
