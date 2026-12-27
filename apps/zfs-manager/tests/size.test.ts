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

test("uses quota-aware dataset availability from the inventory", () => {
  const item = {
    kind: "dataset" as const,
    used: "3000",
    available: "3000",
    properties: {
      usedbydataset: "1000",
      usedbychildren: "0",
      usedbysnapshots: "2000",
      available: "1800000000000",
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

test("uses logical volume capacity instead of pool availability", () => {
  expect(
    getZFSUsageSegments({
      kind: "volume",
      used: "10890000000",
      available: "1810000000000",
      referenced: "10890000000",
      volsize: "53690000000",
      properties: {
        usedbydataset: "10890000000",
        usedbychildren: "0",
        usedbysnapshots: "0",
        available: "1810000000000",
      },
    }),
  ).toEqual([
    { key: "used", bytes: 10890000000 },
    { key: "available", bytes: 42800000000 },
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
