import { useApi } from "@hooks/useApi";
import { useRbac } from "@hooks/useRbac";
import { JournalPage, JournalUnitPage } from "@pages/JournalPage";
import { QueryProvider } from "@providers/QueryProvider";
import { fireEvent, screen, within } from "@testing-library/react";
import { renderWithLanguage } from "@tests/unit/test-utils/language";
import { MemoryRouter, Route, Routes } from "react-router-dom";

vi.mock("@hooks/useApi");
vi.mock("@hooks/useRbac");

const chunk = {
  success: true,
  data: {
    entries: [
      {
        cursor: "s=one",
        timestamp: "1793558018131899",
        message: "Disk ready",
        unit: "disk.service",
      },
    ],
    next_cursor: "s=one",
    has_more: true,
  },
};
const get = vi.fn((path: string) => ({
  execute: async () =>
    new Response(
      JSON.stringify(
        path.startsWith("/api/journal/units")
          ? { success: true, data: { units: ["disk.service", "ssh.service"] } }
          : chunk,
      ),
      { status: 200 },
    ),
}));
const post = vi.fn(() => ({
  execute: async () =>
    new Response(JSON.stringify({ success: true, completed: true }), { status: 200 }),
}));

/** Mounts the page with the requested security role and mocked gateway. */
const renderPage = (allowed: boolean): void => {
  vi.mocked(useRbac).mockReturnValue({ requireSecurity: () => allowed } as ReturnType<
    typeof useRbac
  >);
  vi.mocked(useApi).mockReturnValue({ get, post } as unknown as ReturnType<typeof useApi>);
  renderWithLanguage(
    <QueryProvider>
      <MemoryRouter
        initialEntries={["/logging/journal"]}
        future={{ v7_startTransition: true, v7_relativeSplatPath: true }}
      >
        <Routes>
          <Route path="/logging/journal" element={<JournalPage />} />
          <Route path="/logging/journal/:unit" element={<JournalUnitPage />} />
        </Routes>
      </MemoryRouter>
    </QueryProvider>,
  );
};

/** Opens a service journal and waits for its first loaded entry. */
async function openDiskJournal() {
  renderPage(true);
  fireEvent.click(await screen.findByRole("link", { name: "disk.service" }));
  const dialog = within(screen.getByTestId("journal-unit-page"));
  await dialog.findByText("Disk ready");
  return dialog;
}

describe("JournalPage", () => {
  test("hides journal controls without security access", () => {
    renderPage(false);
    expect(screen.queryByTestId("journal-browse")).not.toBeInTheDocument();
  });

  test("loads structured entries into the modal", async () => {
    renderPage(true);
    fireEvent.click(screen.getByTestId("journal-browse"));
    expect(await screen.findByText("Disk ready")).toBeInTheDocument();
  });

  test("marks literal message matches in loaded entries", async () => {
    renderPage(true);
    fireEvent.click(screen.getByTestId("journal-browse"));
    await screen.findByText("Disk ready");
    fireEvent.change(screen.getByRole("textbox", { name: "Search loaded entries" }), {
      target: { value: "disk" },
    });
    expect(screen.getByText("Disk", { selector: "mark" })).toBeInTheDocument();
  });

  test("searches the loaded global journal without requesting more entries", async () => {
    renderPage(true);
    fireEvent.click(screen.getByTestId("journal-browse"));
    await screen.findByText("Disk ready");
    get.mockClear();
    fireEvent.change(screen.getByRole("textbox", { name: "Search loaded entries" }), {
      target: { value: "unmatched" },
    });
    expect(get).not.toHaveBeenCalled();
  });

  test("queries the chosen service when opening its journal", async () => {
    await openDiskJournal();
    expect(get).toHaveBeenCalledWith(expect.stringContaining("unit=disk.service"));
  });

  test("filters the loaded service journal entries in memory", async () => {
    const dialog = await openDiskJournal();
    fireEvent.change(dialog.getByRole("textbox", { name: "Search loaded entries" }), {
      target: { value: "message with no match" },
    });
    expect(dialog.queryByText("Disk ready")).not.toBeInTheDocument();
  });

  test("queries the selected matching unit", async () => {
    renderPage(true);
    fireEvent.click(screen.getByTestId("journal-browse"));
    await screen.findByText("Disk ready");
    fireEvent.mouseDown(screen.getByRole("combobox", { name: "Systemd unit" }));
    fireEvent.click(screen.getByRole("option", { name: "disk.service" }));
    fireEvent.click(screen.getByTestId("journal-apply-filters"));
    await screen.findByText("Disk ready");
    expect(get).toHaveBeenCalledWith(expect.stringContaining("unit=disk.service"));
  });
});
