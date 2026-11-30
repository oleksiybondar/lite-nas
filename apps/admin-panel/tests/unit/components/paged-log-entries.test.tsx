import { PagedLogEntries } from "@components/logging/LogEntriesTable";
import { fireEvent, screen, within } from "@testing-library/react";
import { renderWithLanguage } from "@tests/unit/test-utils/language";

/** Supplies enough log entries to require a second client-side page. */
const entries = Array.from({ length: 40 }, (_, id) => ({
  id,
  time: "",
  order: id,
  level: "",
  source: "",
  message: `Message ${id}`,
}));

test.each(["journal", "log-file"] as const)("only mounts one page of %s entries", (name) => {
  renderWithLanguage(<PagedLogEntries entries={entries} name={name} search="" />);
  expect(within(screen.getByTestId(`${name}-entries`)).getAllByRole("row")).toHaveLength(26);
});

test("moves to the next page using entries already loaded in the browser", () => {
  renderWithLanguage(<PagedLogEntries entries={entries} name="journal" search="" />);
  fireEvent.click(screen.getByRole("button", { name: "Next page" }));
  expect(screen.getByText("Message 0")).toBeInTheDocument();
});
