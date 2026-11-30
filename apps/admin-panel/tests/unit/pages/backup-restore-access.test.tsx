import { useRbac } from "@hooks/useRbac";
import { BackupRestorePage } from "@pages/BackupRestorePage";
import { buildAppNavigationItems } from "@routes/navigation";
import { screen } from "@testing-library/react";
import { renderWithLanguage } from "@tests/unit/test-utils/language";
import { MemoryRouter, Route, Routes } from "react-router-dom";

vi.mock("@hooks/useRbac");

/** Opens the protected page as a non-admin. */
const renderNonAdmin = (): void => {
  vi.mocked(useRbac).mockReturnValue({ requireAdmin: () => false } as ReturnType<typeof useRbac>);
  renderWithLanguage(
    <MemoryRouter initialEntries={["/backup-restore"]}>
      <Routes>
        <Route path="/backup-restore" element={<BackupRestorePage />} />
        <Route path="/" element={<div>Dashboard</div>} />
      </Routes>
    </MemoryRouter>,
  );
};

describe("backup and restore administrator access", () => {
  test("shows the sidebar entry to administrators", () => {
    const items = buildAppNavigationItems({
      requireAdmin: () => true,
      requireOperator: () => true,
      requireSecurity: () => true,
    });
    expect(items.some((item) => item.path === "/backup-restore")).toBe(true);
  });

  test("hides the sidebar entry from security officers", () => {
    const items = buildAppNavigationItems({
      requireAdmin: () => false,
      requireOperator: () => false,
      requireSecurity: () => true,
    });
    expect(items.some((item) => item.path === "/backup-restore")).toBe(false);
  });

  test("does not mount the backup iframe for a non-admin", () => {
    renderNonAdmin();
    expect(screen.queryByTestId("backup-restore-frame")).not.toBeInTheDocument();
  });

  test("mounts the standalone backup iframe for an administrator", () => {
    vi.mocked(useRbac).mockReturnValue({ requireAdmin: () => true } as ReturnType<typeof useRbac>);
    renderWithLanguage(
      <MemoryRouter>
        <BackupRestorePage />
      </MemoryRouter>,
    );
    expect(screen.getByTestId("backup-restore-frame")).toHaveAttribute(
      "src",
      "/apps/backup-restore/",
    );
  });

  test("does not repeat the embedded backup page heading", () => {
    vi.mocked(useRbac).mockReturnValue({ requireAdmin: () => true } as ReturnType<typeof useRbac>);
    renderWithLanguage(
      <MemoryRouter>
        <BackupRestorePage />
      </MemoryRouter>,
    );
    expect(screen.queryByRole("heading", { name: "Backup and restore" })).not.toBeInTheDocument();
  });
});
