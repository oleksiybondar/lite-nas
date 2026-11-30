import { PagedLogEntries } from "@components/logging/LogEntriesTable";
import { parseLog } from "@components/logging/LogFileViewer/helpers";
import { saveLoggingPageSize } from "@helpers/logging-settings";
import { fireEvent, screen, within } from "@testing-library/react";
import { renderWithLanguage } from "@tests/unit/test-utils/language";

/** Supplies enough log entries to require a second client-side page. */
const entries = Array.from({ length: 125 }, (_, id) => ({
  id,
  time: "",
  order: id,
  level: "",
  source: "",
  message: `Message ${id}`,
}));

test.each(["journal", "log-file"] as const)("only mounts one page of %s entries", (name) => {
  renderWithLanguage(<PagedLogEntries entries={entries} name={name} search="" />);
  expect(within(screen.getByTestId(`${name}-entries`)).getAllByRole("row")).toHaveLength(51);
});

test("moves to the next page using entries already loaded in the browser", () => {
  renderWithLanguage(<PagedLogEntries entries={entries} name="journal" search="" />);
  fireEvent.click(screen.getByRole("button", { name: "Next page" }));
  expect(screen.getByText("Message 74")).toBeInTheDocument();
});

test("uses the saved page size for the shared table", () => {
  saveLoggingPageSize(25);
  try {
    renderWithLanguage(<PagedLogEntries entries={entries} name="log-file" search="" />);
    expect(within(screen.getByTestId("log-file-entries")).getAllByRole("row")).toHaveLength(26);
  } finally {
    localStorage.removeItem("lite-nas-logging-page-size");
  }
});

test("shows the warning icon with a tooltip label in the first column", () => {
  const warning = {
    id: 1,
    time: "",
    order: 1,
    level: "warning",
    source: "file-service",
    message: "Read failed",
  };
  renderWithLanguage(<PagedLogEntries entries={[warning]} name="log-file" search="" />);
  const [row] = within(screen.getByTestId("log-file-entries")).getAllByRole("row").slice(1);
  if (!row) throw new Error("Missing log entry.");
  expect(within(row).getAllByRole("cell")[0]).toContainElement(screen.getByLabelText("Warning"));
});

test("shows a nanosecond ISO timestamp as a local date and time on separate lines", () => {
  const time = new Date(2026, 10, 30, 17, 14, 23, 443)
    .toISOString()
    .replace(".443Z", ".443235993Z");
  const logs = parseLog(`${time} localhost file-service: Read failed`, "syslog");

  const { container } = renderWithLanguage(
    <PagedLogEntries entries={logs} name="log-file" search="" />,
  );

  expect(container.querySelector("time")?.innerHTML).toBe("11/30/2026,<br>5:14:23 PM");
});

test("keeps a raw log view free of severity icons", () => {
  const entry = {
    id: 1,
    time: "",
    order: 1,
    level: "warning",
    source: "",
    message: "warning in plain text",
  };
  renderWithLanguage(<PagedLogEntries entries={[entry]} name="log-file" search="" raw />);
  expect(screen.queryByTestId("log-level-icon-warning")).not.toBeInTheDocument();
});

test("marks a line that did not match the configured parser", () => {
  const unmatched = {
    id: 1,
    time: "",
    order: 1,
    level: "",
    source: "",
    message: "Unmatched",
    parsed: false,
  };
  renderWithLanguage(<PagedLogEntries entries={[unmatched]} name="log-file" search="" />);
  expect(screen.getByLabelText("Unparsed")).toBeInTheDocument();
});
