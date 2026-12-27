// @vitest-environment jsdom
import { LanguageProvider } from "@lite-nas/language";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { AuxiliaryServicesSettings } from "./AuxiliaryServicesSettings";
import {
  cleanupAIMetadata,
  loadApplicationSettings,
  startAIModels,
  updateApplicationSetting,
} from "./api";

vi.mock("./api", () => ({
  cleanupAIMetadata: vi.fn(),
  loadApplicationSettings: vi.fn(),
  startAIModels: vi.fn(),
  updateApplicationSetting: vi.fn(),
}));

const offload = {
  name: "ai.offload",
  value: "true",
  description: "Unload idle models",
} as const;

/** Mounts the administrator AI settings using a controlled server policy. */
async function renderSettings(
  value: "true" | "false" = "true",
  models = true,
  name: "ai.offload" | "ai.singleBackgroundModel" = "ai.offload",
) {
  vi.mocked(loadApplicationSettings).mockResolvedValue([{ name, value, description: "" }]);
  render(
    <LanguageProvider>
      <AuxiliaryServicesSettings models={models} />
    </LanguageProvider>,
  );
  await waitFor(() => expect(loadApplicationSettings).toHaveBeenCalled());
}

beforeEach(() => {
  vi.resetAllMocks();
  window.localStorage.clear();
});
afterEach(cleanup);

test("IR-004: the default server policy displays offloading as enabled", async () => {
  await renderSettings();
  const control = await screen.findByRole<HTMLInputElement>("switch", {
    name: "Enable model offloading",
  });
  expect(control.checked).toBe(true);
});

test("IR-004: a saved false displays offloading as disabled", async () => {
  await renderSettings("false");
  const control = await screen.findByRole<HTMLInputElement>("switch", {
    name: "Enable model offloading",
  });
  expect(control.checked).toBe(false);
});

test.each([
  ["true", "false"],
  ["false", "true"],
] as const)("IR-004: changing %s sends the offload policy %s", async (current, next) => {
  vi.mocked(updateApplicationSetting).mockResolvedValue({ ...offload, value: next });
  await renderSettings(current);
  fireEvent.click(await screen.findByRole("switch", { name: "Enable model offloading" }));
  await waitFor(() => expect(updateApplicationSetting).toHaveBeenCalledWith("ai.offload", next));
});

test("IR-004: offload save failures are visible", async () => {
  vi.mocked(updateApplicationSetting).mockRejectedValue(new Error("500"));
  await renderSettings();
  fireEvent.click(await screen.findByRole("switch", { name: "Enable model offloading" }));
  expect(await screen.findByRole("alert")).toBeTruthy();
});

test("AI service start failures are reported as manual rather than automatic retries", async () => {
  vi.mocked(updateApplicationSetting).mockRejectedValue(new Error("503"));
  vi.mocked(loadApplicationSettings).mockResolvedValue([
    { name: "ai.captions", value: "local", description: "" },
  ]);
  render(
    <LanguageProvider>
      <AuxiliaryServicesSettings models />
    </LanguageProvider>,
  );
  await waitFor(() => expect(loadApplicationSettings).toHaveBeenCalled());
  fireEvent.click(await screen.findByRole("switch", { name: "Image captions" }));
  expect(
    await screen.findByText(
      "The setting was saved, but the AI service action failed. Check its status; failed starts require a manual retry.",
    ),
  ).toBeTruthy();
});

test("IR-004: offloading is not shown among non-AI auxiliary services", async () => {
  await renderSettings("true", false);
  expect(screen.queryByRole("switch", { name: "Enable model offloading" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Start AI models" })).toBeNull();
});

test("AI settings start enabled models through the explicit action", async () => {
  vi.mocked(startAIModels).mockResolvedValue(["ai.captions"]);
  await renderSettings();
  fireEvent.click(await screen.findByRole("button", { name: "Start AI models" }));
  await waitFor(() => expect(startAIModels).toHaveBeenCalledOnce());
  expect(await screen.findByText("Enabled AI services have been started.")).toBeTruthy();
});

test("AI metadata cleanup requires typed confirmation and reports the removed record count", async () => {
  vi.mocked(cleanupAIMetadata).mockResolvedValue(17);
  await renderSettings();
  fireEvent.click(await screen.findByRole("button", { name: "Clean AI metadata" }));
  const confirm = await screen.findByTestId("confirm-action-submit");
  expect((confirm as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(screen.getByRole("textbox", { name: "Type yes to confirm" }), {
    target: { value: "yes" },
  });
  fireEvent.click(confirm);
  await waitFor(() => expect(cleanupAIMetadata).toHaveBeenCalledOnce());
  expect(await screen.findByText("Removed 17 AI-generated metadata records.")).toBeTruthy();
});

test.each(["true", "false"] as const)(
  "IR-005: single background model displays saved %s",
  async (value) => {
    await renderSettings(value, true, "ai.singleBackgroundModel");
    const control = await screen.findByRole<HTMLInputElement>("switch", {
      name: "Single background model",
    });
    expect(control.checked).toBe(value === "true");
  },
);

test.each([
  ["true", "false"],
  ["false", "true"],
] as const)("IR-005: single background model changes from %s to %s", async (current, next) => {
  vi.mocked(updateApplicationSetting).mockResolvedValue({
    name: "ai.singleBackgroundModel",
    value: next,
    description: "",
  });
  await renderSettings(current, true, "ai.singleBackgroundModel");
  fireEvent.click(await screen.findByRole("switch", { name: "Single background model" }));
  await waitFor(() =>
    expect(updateApplicationSetting).toHaveBeenCalledWith("ai.singleBackgroundModel", next),
  );
});
