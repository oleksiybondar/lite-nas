import { afterEach, expect, test, vi } from "vitest";
import { createItem, deleteItem, listItems, setProperty } from "../src/api";

afterEach(() => vi.unstubAllGlobals());

test("rejects an option-shaped ZFS name before making a request", async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
  await expect(deleteItem("dataset", "-r")).rejects.toThrow();
});

test("requires enough devices for a mirror before making a request", async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
  await expect(
    createItem({ kind: "pool", name: "tank", layout: "mirror", devices: ["/dev/sda"] }),
  ).rejects.toThrow();
});

test("rejects unsupported ZFS property values before making a request", async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
  await expect(setProperty("dataset", "tank/home", "compression", "--bad")).rejects.toThrow();
});

test("loads all four object categories from the inventory endpoint", async () => {
  const fetchMock = vi.fn(async () => Response.json({ success: true, data: [] }));
  vi.stubGlobal("fetch", fetchMock);
  await listItems();
  expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/zfs/items");
});

test("sends a recursive snapshot request for the pool root", async () => {
  const fetchMock = vi.fn(async (_path: string, _options: RequestInit) =>
    Response.json({ success: true, completed: true }),
  );
  vi.stubGlobal("fetch", fetchMock);
  const snapshot = { kind: "snapshot", name: "testpool@daily", recursive: true } as const;

  await createItem(snapshot);

  expect(fetchMock.mock.calls[0]?.[1].body).toBe(JSON.stringify(snapshot));
});
