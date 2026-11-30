import { afterEach, expect, test, vi } from "vitest";
import { useApi } from "../src/hooks/useApi";

afterEach(() => vi.unstubAllGlobals());

test.each(["/api/other", "/api/security/automations", "//evil.test/api/system/automations/tasks"])(
  "rejects requests outside Automation gateway routes: %s",
  async (path) => {
    vi.stubGlobal("fetch", vi.fn());
    await expect(useApi().get(path).execute()).rejects.toThrow();
  },
);

test("keeps API methods stable across provider renders", () => {
  expect(useApi().get).toBe(useApi().get);
});

test("retries an Automation request after session refresh", async () => {
  const fetchRequest = vi
    .fn()
    .mockResolvedValueOnce(new Response(null, { status: 401 }))
    .mockResolvedValueOnce(new Response(null, { status: 200 }))
    .mockResolvedValueOnce(new Response(null, { status: 204 }));
  vi.stubGlobal("fetch", fetchRequest);
  const response = await useApi().get("/api/system/automations/tasks").execute();
  expect(response.status).toBe(204);
});
