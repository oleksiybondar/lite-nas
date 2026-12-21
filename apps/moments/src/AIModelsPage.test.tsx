// @vitest-environment jsdom
import { LanguageProvider } from "@lite-nas/language";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { AIModelsPage } from "./AIModelsPage";
import { loadAIModels, restartAIModel, unloadAIModel } from "./api";
import { MomentsOperationsProvider } from "./MomentsOperationsContext";
import type { AIModelStatus } from "./schemas";

vi.mock("./api", () => ({
  loadAIModels: vi.fn(),
  restartAIModel: vi.fn(),
  unloadAIModel: vi.fn(),
  reloadAIModel: vi.fn(),
  upgradeAIModel: vi.fn(),
  clearMomentsQueue: vi.fn(),
}));

/** Mounts one configured worker with the real operations state and English labels. */
function renderModel(id: AIModelStatus["id"] = "caption", administrator = true): void {
  vi.mocked(loadAIModels).mockResolvedValue([
    {
      id,
      name: id,
      status: "running",
      configured: true,
      processes: 1,
      reloadSupported: id !== "translate",
      upgradeSupported: false,
      upgradeStatus: "idle",
    },
  ]);
  render(
    <LanguageProvider>
      <MomentsOperationsProvider enabled={administrator} section="models">
        <AIModelsPage isAdministrator={administrator} />
      </MomentsOperationsProvider>
    </LanguageProvider>,
  );
}

beforeEach(() => {
  vi.resetAllMocks();
  window.localStorage.clear();
});
afterEach(cleanup);

test.each(["caption", "embedding", "translate"] as const)(
  "IR-005: the offload button releases the %s model",
  async (id) => {
    vi.mocked(unloadAIModel).mockResolvedValue();
    renderModel(id);
    fireEvent.click(await screen.findByRole("button", { name: "Offload model" }));
    await waitFor(() => expect(unloadAIModel).toHaveBeenCalledWith(id));
  },
);

test("IR-005: a failed manual offload is visible", async () => {
  vi.mocked(unloadAIModel).mockRejectedValue(new Error("worker unavailable"));
  renderModel();
  fireEvent.click(await screen.findByRole("button", { name: "Offload model" }));
  expect(await screen.findByText("Could not offload the model from memory.")).toBeTruthy();
});

test("IR-005: a non-administrator has no offload control", () => {
  renderModel("caption", false);
  expect(screen.queryByRole("button", { name: "Offload model" })).toBeNull();
});

test("AI model cards allow administrators to manually restart a worker service", async () => {
  vi.mocked(restartAIModel).mockResolvedValue();
  renderModel();
  fireEvent.click(await screen.findByRole("button", { name: "Start / restart service" }));
  await waitFor(() => expect(restartAIModel).toHaveBeenCalledWith("caption"));
});

test.each(["Offloading…", "Reload model"])("IR-005: unload progress disables %s", async (name) => {
  let finish: (() => void) | undefined;
  vi.mocked(unloadAIModel).mockReturnValue(
    new Promise<void>((resolve) => {
      finish = resolve;
    }),
  );
  renderModel();
  fireEvent.click(await screen.findByRole("button", { name: "Offload model" }));
  const control = await screen.findByRole<HTMLButtonElement>("button", { name });
  expect(control.disabled).toBe(true);
  await act(async () => finish?.());
});
