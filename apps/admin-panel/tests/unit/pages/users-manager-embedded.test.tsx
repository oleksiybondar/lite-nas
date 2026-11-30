import { useRbac } from "@hooks/useRbac";
import { AccountsPage } from "@pages/AccountsPage";
import { screen } from "@testing-library/react";
import { renderWithLanguage as render } from "@tests/unit/test-utils/language";

vi.mock("@hooks/useRbac");

/** Supplies the host-group guard used by Accounts routes. */
const stubAccountAccess = (allowed: boolean): void => {
  vi.mocked(useRbac).mockReturnValue({ requireSecurity: () => allowed } as ReturnType<
    typeof useRbac
  >);
};

// Requirements: users-manager/FR-001.
test.each(["overview", "users", "system-users", "groups"] as const)(
  "%s route embeds the standalone Users Manager app",
  (view) => {
    stubAccountAccess(true);
    render(<AccountsPage view={view} />);
    expect(screen.getByTestId("users-manager-frame")).toHaveAttribute(
      "src",
      `/apps/users-manager/${view}/`,
    );
  },
);

// Requirements: users-manager/FR-001.
test("unauthorized users cannot open the embedded Accounts app", () => {
  stubAccountAccess(false);
  render(<AccountsPage view="users" />);
  expect(screen.queryByTestId("users-manager-frame")).not.toBeInTheDocument();
});
