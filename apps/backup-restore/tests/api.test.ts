// Requirements: backup-restore/IR-004.
import { afterEach, expect, test, vi } from "vitest";
import { useApi } from "../src/hooks/useApi";

afterEach(() => vi.unstubAllGlobals());

test.each(["/api/other", "//evil.test/api/backup-restore/applications", "/api/backup-restore"])(
  "rejects a request outside the Backup and Restore gateway mount: %s",
  async (path) => {
    const fetchRequest = vi.fn();
    vi.stubGlobal("fetch", fetchRequest);
    await expect(useApi().get(path).execute()).rejects.toThrow();
  },
);

test("serializes a validated restore payload for the gateway", async () => {
  const fetchRequest = vi.fn(async () => new Response(null, { status: 204 }));
  vi.stubGlobal("fetch", fetchRequest);
  await useApi()
    .post("/api/backup-restore/restore-by-name", { name: "nightly", mode: "replace" })
    .execute();
  expect(fetchRequest).toHaveBeenCalledWith(
    "/api/backup-restore/restore-by-name",
    expect.objectContaining({ method: "POST", body: '{"name":"nightly","mode":"replace"}' }),
  );
});
