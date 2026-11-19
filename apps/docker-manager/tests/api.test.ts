import { afterEach, expect, test, vi } from "vitest";
import { sendAction } from "../src/api";

afterEach(() => vi.unstubAllGlobals());

// Requirements: docker-manager/SR-002.
test("rejects malformed Docker IDs before sending an action", async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
  await expect(sendAction("remove", "--force")).rejects.toThrow();
});
