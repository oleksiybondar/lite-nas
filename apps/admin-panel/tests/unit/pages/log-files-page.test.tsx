import { useApi } from "@hooks/useApi";
import { useRbac } from "@hooks/useRbac";
import { LogFileDetailPage } from "@pages/LogFileDetailPage";
import { LogFilesPage } from "@pages/LogFilesPage";
import { QueryProvider } from "@providers/QueryProvider";
import { fireEvent, screen } from "@testing-library/react";
import { renderWithLanguage } from "@tests/unit/test-utils/language";
import { MemoryRouter, Route, Routes } from "react-router-dom";

vi.mock("@hooks/useApi");
vi.mock("@hooks/useRbac");

/** Supplies the File Service metadata for a file or directory below the log root. */
function logEntry(name: string, kind: "file" | "directory" = "file") {
  return {
    path: `/var/log/${name}`,
    name: name.split("/").at(-1),
    kind,
    size: null,
    owner: null,
    group: null,
    permissions: null,
    last_modified: null,
  };
}

/** Returns the fallback response for each of the directories in the test tree. */
function fallbackListing(path: string): Response {
  if (path.includes("?recursive")) return new Response(null, { status: 503 });
  if (path === "/ls/var/log") {
    return new Response(
      JSON.stringify([logEntry("lite-nas", "directory"), logEntry("private", "directory")]),
    );
  }
  if (path === "/ls/var/log/lite-nas")
    return new Response(JSON.stringify([logEntry("lite-nas/service.log")]));
  return new Response(null, { status: 403 });
}

/** Mounts the authorized catalog and file route with current and rotated logs. */
function renderFiles(listingFails = false) {
  const listing = ["custom", "custom.log.1", "other.log"].map((name) => logEntry(name));
  const get = (path: string) => ({
    execute: async () =>
      listingFails ? fallbackListing(path) : new Response(JSON.stringify(listing)),
    header: () => ({
      execute: async () =>
        new Response("Unstructured entry", {
          status: 206,
          headers: { "Content-Range": "bytes 0-17/18" },
        }),
    }),
  });
  vi.mocked(useRbac).mockReturnValue({ requireSecurity: () => true } as ReturnType<typeof useRbac>);
  vi.mocked(useApi).mockReturnValue({ get } as unknown as ReturnType<typeof useApi>);
  renderWithLanguage(
    <QueryProvider>
      <MemoryRouter
        initialEntries={["/logging/files"]}
        future={{ v7_startTransition: true, v7_relativeSplatPath: true }}
      >
        <Routes>
          <Route path="/logging/files" element={<LogFilesPage />} />
          <Route path="/logging/files/view" element={<LogFileDetailPage />} />
        </Routes>
      </MemoryRouter>
    </QueryProvider>,
  );
}

test("excludes rotated logs from the catalog", async () => {
  renderFiles();
  await screen.findByRole("link", { name: "/var/log/custom" });
  expect(screen.queryByRole("link", { name: "/var/log/custom.log.1" })).not.toBeInTheDocument();
});

test("opens discovered logs without a registered parser as text", async () => {
  renderFiles();
  fireEvent.click(await screen.findByRole("link", { name: "/var/log/custom" }));
  expect(await screen.findByText("Unstructured entry")).toBeInTheDocument();
});

test("shows readable logs after a recursive listing hits an unreadable directory", async () => {
  renderFiles(true);
  expect(
    await screen.findByRole("link", { name: "/var/log/lite-nas/service.log" }),
  ).toBeInTheDocument();
});

test("labels a file with no configured parser as plain text", async () => {
  renderFiles();
  fireEvent.click(await screen.findByRole("link", { name: "/var/log/custom" }));
  expect(await screen.findByText("Plain text")).toBeInTheDocument();
});
