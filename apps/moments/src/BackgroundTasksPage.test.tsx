// @vitest-environment jsdom
import { LanguageProvider } from "@lite-nas/language";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { loadMomentsQueue } from "./api";
import { BackgroundTasksPage } from "./BackgroundTasksPage";
import { MomentsOperationsProvider } from "./MomentsOperationsContext";

vi.mock("./api", () => ({
  loadMomentsQueue: vi.fn(),
  clearMomentsQueue: vi.fn(),
}));

beforeEach(() => {
  vi.resetAllMocks();
  window.localStorage.clear();
});
afterEach(cleanup);

test("IR-005: the queue shows each entry's worker column", async () => {
  vi.mocked(loadMomentsQueue).mockResolvedValue({
    items: [
      {
        id: "task",
        galleryId: "gallery",
        galleryName: "Trip",
        type: "CAPTION",
        worker: "captions",
        user: "alice",
        force: false,
        createdAt: "now",
      },
    ],
  });
  render(
    <LanguageProvider>
      <MomentsOperationsProvider enabled section="queue">
        <BackgroundTasksPage isAdministrator />
      </MomentsOperationsProvider>
    </LanguageProvider>,
  );
  expect(await screen.findByText("Worker: Captions")).toBeTruthy();
});
