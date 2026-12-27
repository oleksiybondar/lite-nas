import {
  systemServiceInventoryResponseSchema,
  watchdogTargetsUpdateSchema,
} from "@schemas/management/service-watchdog";

const escapedUnit = String.raw`systemd-fsck@dev-disk-by\x2duuid-4DE9\x2d3F40.service`;

describe("service monitoring unit names", () => {
  test("loads an inventory containing escaped systemd unit names", () => {
    expect(
      systemServiceInventoryResponseSchema.safeParse({
        success: true,
        timestamp: "2026-12-18T00:00:00Z",
        data: [
          {
            name: escapedUnit,
            load_state: "loaded",
            active_state: "active",
            sub_state: "exited",
            description: "File System Check",
          },
        ],
      }).success,
    ).toBe(true);
  });

  test.each([
    ["escaped instance", escapedUnit, true],
    ["colon instance", "example@device:1.service", true],
    ["option-shaped", "--host=evil.service", false],
    ["path-shaped", "../ssh.service", false],
    ["wildcard", "ssh*.service", false],
    ["malformed escape", String.raw`example\xZZ.service`, false],
    ["bare backslash", String.raw`example\name.service`, false],
  ])("validates a %s Watchdog target", (_name, unit, expected) => {
    expect(
      watchdogTargetsUpdateSchema.safeParse({
        targets: [{ unit, desired_state: "running", recover: true }],
      }).success,
    ).toBe(expected);
  });
});
