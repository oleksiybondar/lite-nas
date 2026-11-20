import { afterEach, expect, test, vi } from "vitest";
import { fetchContainers, fetchImages, sendAction } from "../src/api";

afterEach(() => vi.unstubAllGlobals());

// Requirements: docker-manager/SR-002.
test("rejects malformed Docker IDs before sending an action", async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
  await expect(sendAction("remove", "--force")).rejects.toThrow();
});

// Requirements: docker-manager/FR-001, docker-manager/FR-002, docker-manager/IR-003.
test("container inventory refreshes an expired session before retrying", async () => {
  let refreshed = false;
  let refreshCount = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL): Promise<Response> => {
      const path = String(input);
      if (path === "/api/auth/refresh") {
        refreshCount += 1;
        refreshed = true;
        return Response.json({});
      }
      return refreshed
        ? Response.json({ success: true, data: [] })
        : new Response(null, { status: 401 });
    }),
  );

  await fetchContainers();

  expect(refreshCount).toBe(1);
});

// Requirements: docker-manager/FR-002, docker-manager/IR-003.
test("images page requests only the images endpoint", async () => {
  const fetchMock = vi.fn(async () => Response.json({ success: true, data: [] }));
  vi.stubGlobal("fetch", fetchMock);

  await fetchImages();

  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual(["/api/docker/images"]);
});
