import { languageStorageKey } from "@lite-nas/language";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "../src/App";

/** Stubs the same-origin profile, principal, and task endpoints. */
const stubGateway = ({
  role = "",
  profile = null,
  activeIntegrityTask = null,
  terminalIntegrityTask = null,
  activeAntivirusTasks = [],
}: {
  role?: string;
  profile?: object | null;
  activeIntegrityTask?: object | null;
  terminalIntegrityTask?: object | null;
  activeAntivirusTasks?: object[];
} = {}): void => {
  const responses: Record<string, () => Response> = {
    "/f/profile/ui": () => (profile ? Response.json(profile) : new Response(null, { status: 404 })),
    "/api/auth/me": () =>
      Response.json({ success: true, data: { authenticated: true, roles: role ? [role] : [] } }),
    "/api/security/tasks/integrity/info": () =>
      Response.json({
        success: true,
        data: { baseline_available: false, baseline_path: "/var/lib/aide" },
      }),
    "/api/security/tasks/integrity/active-tasks": () =>
      Response.json({
        success: true,
        data: { tasks: activeIntegrityTask ? [activeIntegrityTask] : [] },
      }),
    "/api/security/tasks/antivirus/info": () =>
      Response.json({
        success: true,
        data: { state: "ready", update_state: "idle", signature_database_count: 1 },
      }),
    "/api/security/tasks/antivirus/active-tasks": () =>
      Response.json({
        success: true,
        data: { tasks: activeAntivirusTasks },
      }),
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
      const path = String(input);
      const taskResponse = respondToSavedTask(path, init?.method, terminalIntegrityTask);
      if (taskResponse) return taskResponse;
      const respond = responses[path];
      if (!respond) throw new Error(`Unexpected request: ${path}`);
      return respond();
    }),
  );
};

const antivirusQueueTasks = [
  {
    task_id: "c".repeat(32),
    kind: "antivirus-scan",
    state: "running",
    target: "/srv/files/alice",
    source: "user",
    requested_by: "alice",
    output: "",
    progress: { percent: 35, message: "Scanning current mount" },
  },
  {
    task_id: "d".repeat(32),
    kind: "antivirus-scan",
    state: "queued",
    target: "/media/backup",
    source: "mount_event",
    output: "",
  },
];

/** Responds to status and clear requests for the saved terminal task in the scenario. */
function respondToSavedTask(
  path: string,
  method: string | undefined,
  terminalTask: object | null,
): Response | null {
  if (path !== `/api/security/tasks/integrity/tasks/${"b".repeat(32)}`) return null;
  if (method === "DELETE") return Response.json({ success: true, data: { state: "cleared" } });
  return terminalTask ? Response.json({ success: true, data: terminalTask }) : null;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  sessionStorage.clear();
  window.history.replaceState({}, "", "/");
});

// Requirements: security-apps/IR-001.
test("clears the displayed terminal task only after confirming the service is idle", async () => {
  const taskID = "b".repeat(32);
  window.sessionStorage.setItem("security-task:integrity", taskID);
  stubGateway({
    role: "lite-nas-security",
    terminalIntegrityTask: {
      task_id: taskID,
      kind: "integrity-check",
      state: "succeeded",
      output: "AIDE check complete",
    },
  });
  render(<App />);
  const clearButton = await screen.findByRole("button", { name: "Clear result" });
  await waitFor(() => expect(clearButton).toBeEnabled());
  fireEvent.click(clearButton);
  await waitFor(() => expect(screen.queryByText("AIDE check complete")).not.toBeInTheDocument());
  expect(window.sessionStorage.getItem("security-task:integrity")).toBeNull();
});

// Requirements: security-apps/IR-001.
test("default language is English before authorization", async () => {
  stubGateway();
  render(<App />);
  expect(
    await screen.findByText("Security access requires a security or administrator role."),
  ).toBeInTheDocument();
});

// Requirements: security-apps/IR-001.
test("authorized integrity page renders the AIDE workflow", async () => {
  stubGateway({ role: "lite-nas-security" });
  render(<App />);
  expect(await screen.findByText("Generate new baseline")).toBeInTheDocument();
});

// Requirements: security-apps/IR-001.
test("active scheduled integrity task is shown and both controls are disabled", async () => {
  stubGateway({
    role: "lite-nas-security",
    activeIntegrityTask: {
      task_id: "a".repeat(32),
      kind: "integrity-check",
      state: "running",
      source: "timer",
      output: "AIDE finding chunk",
    },
  });
  render(<App />);
  expect(await screen.findByText("AIDE finding chunk")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Start scan" })).toBeDisabled();
  expect(screen.getByRole("button", { name: "Generate new baseline" })).toBeDisabled();
});

// Requirements: security-apps/IR-001.
test("AIDE active queue identifies timer-triggered integrity checks", async () => {
  stubGateway({
    role: "lite-nas-security",
    activeIntegrityTask: {
      task_id: "a".repeat(32),
      kind: "integrity-check",
      state: "running",
      source: "timer",
      output: "",
    },
  });
  render(<App />);
  const queue = await screen.findByTestId("background-task-queue");
  const row = within(queue).getByTestId(`background-task-queue-${"a".repeat(32)}`);
  expect([
    within(row).getByText("1. AIDE integrity check · Running").textContent,
    within(row).getByText("Scheduled by timer").textContent,
  ]).toEqual(["1. AIDE integrity check · Running", "Scheduled by timer"]);
});

// Requirements: security-apps/IR-001.
test("AIDE active queue identifies user-requested baseline generation", async () => {
  stubGateway({
    role: "lite-nas-security",
    activeIntegrityTask: {
      task_id: "e".repeat(32),
      kind: "integrity-baseline",
      state: "running",
      source: "user",
      requested_by: "alice",
      output: "",
    },
  });
  render(<App />);
  const queue = await screen.findByTestId("background-task-queue");
  const row = within(queue).getByTestId(`background-task-queue-${"e".repeat(32)}`);
  expect([
    within(row).getByText("1. AIDE baseline creation · Running").textContent,
    within(row).getByText("Started by user").textContent,
    within(row).getByText("Requested by: alice").textContent,
  ]).toEqual(["1. AIDE baseline creation · Running", "Started by user", "Requested by: alice"]);
});

// Requirements: security-apps/IR-001.
test("authorized integrity page shows one Integrity heading", async () => {
  stubGateway({ role: "lite-nas-security" });
  render(<App />);
  await screen.findByText("Generate new baseline");
  expect(screen.getAllByRole("heading", { name: "Integrity" })).toHaveLength(1);
});

// Requirements: security-apps/IR-001.
test("authorized antivirus page renders the ClamAV workflow", async () => {
  window.history.replaceState({}, "", "/apps/security-tasks/antivirus/");
  stubGateway({ role: "sudo" });
  render(<App />);
  expect(await screen.findByText("Update antivirus signatures")).toBeInTheDocument();
});

// Requirements: security-apps/IR-001.
test("manual antivirus scan remains available while another scan is active", async () => {
  window.history.replaceState({}, "", "/apps/security-tasks/antivirus/");
  stubGateway({
    role: "sudo",
    activeAntivirusTasks: [
      {
        task_id: "c".repeat(32),
        kind: "antivirus-scan",
        state: "running",
        output: "",
      },
    ],
  });
  render(<App />);
  expect(await screen.findByRole("button", { name: "Start scan" })).toBeEnabled();
});

// Requirements: security-apps/IR-001.
test("antivirus page lists every queued and running scan", async () => {
  window.history.replaceState({}, "", "/apps/security-tasks/antivirus/");
  stubGateway({ role: "sudo", activeAntivirusTasks: antivirusQueueTasks });
  render(<App />);
  const queue = await screen.findByTestId("background-task-queue");
  const rows = within(queue).getAllByTestId(/^background-task-queue-/);
  const expectedDetails = [
    [
      "1. Antivirus scan · Running",
      "Scan path: /srv/files/alice",
      "Started by user",
      "Requested by: alice",
    ],
    ["2. Antivirus scan · Queued", "Scan path: /media/backup", "Automatic mount scan"],
  ];
  expect({
    order: rows.map((row) => row.textContent?.match(/^\d+/)?.[0]),
    detailsMatch: expectedDetails.every((details, index) =>
      details.every((detail) => rows[index]?.textContent?.includes(detail)),
    ),
    showsTaskIDs: rows.some((row) => row.textContent?.includes("c".repeat(32))),
  }).toEqual({
    order: ["1", "2"],
    detailsMatch: true,
    showsTaskIDs: false,
  });
});

// Requirements: security-monitoring/IR-003.
test("antivirus queue displays signature updates with their requester", async () => {
  const taskID = "f".repeat(32);
  window.history.replaceState({}, "", "/apps/security-tasks/antivirus/");
  stubGateway({
    role: "sudo",
    activeAntivirusTasks: [
      {
        task_id: taskID,
        kind: "antivirus-signature-update",
        state: "queued",
        source: "user",
        requested_by: "alice",
        output: "",
      },
    ],
  });
  render(<App />);
  const queue = await screen.findByTestId("background-task-queue");
  const row = within(queue).getByTestId(`background-task-queue-${taskID}`);
  expect([
    row.textContent?.includes("1. Antivirus signature update · Queued"),
    row.textContent?.includes("Started by user"),
    row.textContent?.includes("Requested by: alice"),
    row.textContent?.includes(taskID),
  ]).toEqual([true, true, true, false]);
});

// Requirements: security-apps/IR-001.
test("authorized antivirus page shows one Antivirus heading", async () => {
  window.history.replaceState({}, "", "/apps/security-tasks/antivirus/");
  stubGateway({ role: "sudo" });
  render(<App />);
  await screen.findByText("Update antivirus signatures");
  expect(screen.getAllByRole("heading", { name: "Antivirus" })).toHaveLength(1);
});

// Requirements: security-apps/IR-001.
test("language selector switches to Ukrainian", async () => {
  stubGateway();
  render(<App />);
  fireEvent.click(await screen.findByTestId("language-selector"));
  fireEvent.click(await screen.findByText("Українська"));
  expect(
    await screen.findByText("Для доступу потрібна роль безпеки або адміністратора."),
  ).toBeInTheDocument();
});

// Requirements: security-apps/IR-001.
test("stored profile language is loaded", async () => {
  stubGateway({ profile: { preferredMode: "dark", preferredLanguage: "da" } });
  render(<App />);
  expect(
    await screen.findByText("Sikkerhedsadgang kræver en sikkerheds- eller administratorrolle."),
  ).toBeInTheDocument();
});

// Requirements: security-apps/IR-001.
test("missing profile keeps browser language", async () => {
  localStorage.setItem(languageStorageKey, "uk");
  stubGateway();
  render(<App />);
  expect(
    await screen.findByText("Для доступу потрібна роль безпеки або адміністратора."),
  ).toBeInTheDocument();
});
