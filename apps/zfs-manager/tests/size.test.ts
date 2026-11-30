import { expect, test } from "vitest";
import { formatZFSSize, getZFSUsageSegments } from "../src/size";

test.each([
  ["0", "0 B"],
  ["999", "999 B"],
  ["1000", "1 KB"],
  ["1500000", "1.5 MB"],
  ["2000000000", "2 GB"],
  ["3000000000000", "3 TB"],
])("formats %s bytes as %s", (bytes, expected) => {
  expect(formatZFSSize(bytes)).toBe(expected);
});

test("builds chart segments from valid ZFS usage properties", () => {
  const item = {
    kind: "dataset" as const,
    used: "3000",
    available: "3000",
    properties: {
      usedbydataset: "1000",
      usedbychildren: "0",
      usedbysnapshots: "2000",
      available: "3000",
      quota: "none",
    },
  };

  expect(getZFSUsageSegments(item)).toEqual([
    { key: "usedByDataset", bytes: 1000 },
    { key: "usedByChildren", bytes: 0 },
    { key: "usedBySnapshots", bytes: 2000 },
    { key: "available", bytes: 3000 },
  ]);
});

test("builds pool chart segments from allocated and free bytes", () => {
  expect(
    getZFSUsageSegments({ kind: "pool", used: "1000", available: "3000", properties: {} }),
  ).toEqual([
    { key: "used", bytes: 1000 },
    { key: "available", bytes: 3000 },
  ]);
});
