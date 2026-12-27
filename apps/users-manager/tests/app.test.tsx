import { languageStorageKey } from "@lite-nas/language";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "../src/App";
import type { AccountUser } from "../src/schemas";

/** Supplies the same-origin profile, principal, and account inventory responses. */
const stubGateway = (
  role: string,
  profile: object | null = null,
  users: AccountUser[] = [],
): void => {
  const responses: Record<string, () => Response> = {
    "/f/profile/ui": () => (profile ? Response.json(profile) : new Response(null, { status: 404 })),
    "/api/auth/me": () =>
      Response.json({ success: true, data: { authenticated: true, roles: role ? [role] : [] } }),
    "/api/users": () => Response.json({ success: true, data: { users, groups: [] } }),
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, options?: RequestInit): Promise<Response> => {
      const path = String(input);
      if (path === "/f/profile/ui" && options?.method === "PUT") return Response.json({});
      const respond = responses[path];
      if (!respond) throw new Error(`Unexpected request: ${path}`);
      return respond();
    }),
  );
};

/** Opens a create-account dialog with the administrator account inventory loaded. */
const openCreateAccountDialog = async (): Promise<void> => {
  window.history.replaceState({}, "", "/apps/users-manager/users/");
  stubGateway("admin");
  render(<App />);
  await screen.findByRole("table", { name: "Users" });
  fireEvent.click(screen.getByRole("button", { name: "Create user" }));
  await screen.findByTestId("accounts-save-button");
};

/** Enters the valid account name required by create-form validation. */
const enterValidAccountName = (): void => {
  fireEvent.change(screen.getByTestId("accounts-name-input"), { target: { value: "alice" } });
};

/** Enters a password and its confirmation in the open account dialog. */
const enterPasswords = (password: string, confirmation: string): void => {
  fireEvent.change(screen.getByTestId("accounts-password-input"), { target: { value: password } });
  fireEvent.change(screen.getByTestId("accounts-confirm-password-input"), {
    target: { value: confirmation },
  });
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  window.history.replaceState({}, "", "/");
});

// Requirements: users-manager/FR-001.
test("administrator sees the standalone Users inventory", async () => {
  window.history.replaceState({}, "", "/apps/users-manager/users/");
  stubGateway("admin");
  render(<App />);
  expect(await screen.findByRole("heading", { name: "Users" })).toBeInTheDocument();
});

// Requirements: users-manager/FR-001.
test("search narrows the Users inventory to accounts with a matching display name", async () => {
  const alice: AccountUser = {
    name: "alice",
    full_name: "Alice Jensen",
    uid: 1000,
    gid: 1000,
    home: "/home/alice",
    shell: "/bin/bash",
    primary_group: "alice",
    groups: ["lite-nas-operator"],
    system: false,
  };
  const bob = {
    ...alice,
    name: "bob",
    full_name: "Bob Hansen",
    uid: 1001,
    gid: 1001,
    home: "/home/bob",
    primary_group: "bob",
  };
  window.history.replaceState({}, "", "/apps/users-manager/users/");
  stubGateway("admin", null, [alice, bob]);
  render(<App />);
  await screen.findByRole("table", { name: "Users" });
  fireEvent.change(screen.getByRole("textbox", { name: "Search users" }), {
    target: { value: "  JENSEN  " },
  });
  const userRows = screen.getAllByRole("row").slice(1);
  expect(userRows.map((row) => row.getAttribute("data-test-name"))).toEqual(["alice"]);
});

// Requirements: users-manager/FR-001.
test("security officer sees the standalone inventory", async () => {
  window.history.replaceState({}, "", "/apps/users-manager/groups/");
  stubGateway("lite-nas-security");
  render(<App />);
  expect(await screen.findByRole("heading", { name: "Groups" })).toBeInTheDocument();
});

// Requirements: users-manager/FR-001.
test("unauthorized principal cannot see Accounts controls", async () => {
  stubGateway("lite-nas-operator");
  render(<App />);
  expect(
    await screen.findByText("Administrator or security officer access is required."),
  ).toBeInTheDocument();
});

// Requirements: users-manager/FR-001.
test("stored profile language is loaded", async () => {
  window.history.replaceState({}, "", "/apps/users-manager/users/");
  stubGateway("admin", { preferredMode: "dark", preferredLanguage: "da" });
  render(<App />);
  expect(await screen.findByRole("heading", { name: "Brugere" })).toBeInTheDocument();
});

// Requirements: users-manager/FR-001.
test("missing profile retains the browser language", async () => {
  localStorage.setItem(languageStorageKey, "uk");
  window.history.replaceState({}, "", "/apps/users-manager/users/");
  stubGateway("admin");
  render(<App />);
  expect(await screen.findByRole("heading", { name: "Користувачі" })).toBeInTheDocument();
});

// Requirements: users-manager/FR-001.
test("keeps account creation disabled for a password that fails host policy", async () => {
  await openCreateAccountDialog();
  enterValidAccountName();
  enterPasswords("weakpass1!", "weakpass1!");
  expect(screen.getByTestId("accounts-save-button")).toBeDisabled();
});

// Requirements: users-manager/FR-001.
test("keeps account creation disabled when password confirmation differs", async () => {
  await openCreateAccountDialog();
  enterValidAccountName();
  enterPasswords("TestPass1!", "TestPass2!");
  expect(screen.getByTestId("accounts-save-button")).toBeDisabled();
});

// Requirements: users-manager/FR-001.
test("shows password confirmation feedback before account submission", async () => {
  await openCreateAccountDialog();
  enterPasswords("TestPass1!", "TestPass2!");
  expect(await screen.findByText("Passwords must match.")).toBeInTheDocument();
});

// Requirements: users-manager/FR-001.
test("enables account creation when password policy and confirmation pass", async () => {
  await openCreateAccountDialog();
  enterValidAccountName();
  enterPasswords("TestPass1!", "TestPass1!");
  expect(screen.getByTestId("accounts-save-button")).toBeEnabled();
});

// Requirements: users-manager/FR-001.
test("language selector switches the standalone inventory", async () => {
  window.history.replaceState({}, "", "/apps/users-manager/users/");
  stubGateway("admin");
  render(<App />);
  fireEvent.click(await screen.findByTestId("language-selector"));
  fireEvent.click(screen.getByText("Dansk"));
  expect(await screen.findByRole("heading", { name: "Brugere" })).toBeInTheDocument();
});
