import { describe, expect, test } from "vitest";
import {
  accountCreateSchema,
  accountGroupsSchema,
  accountNameSchema,
  accountPasswordSchema,
} from "../src/schemas";

describe("Accounts boundary schemas", () => {
  test.each(["root", "--root", "alice:root", "../root", "alice\nroot"])(
    "rejects malformed account name %s",
    (name) => {
      expect(accountNameSchema.safeParse(name).success).toBe(false);
    },
  );

  test("rejects a malformed group replacement", () => {
    expect(accountGroupsSchema.safeParse({ groups: ["--sudo"] }).success).toBe(false);
  });

  test("accepts the administrator preset", () => {
    expect(
      accountCreateSchema.safeParse({
        name: "alice",
        full_name: "Alice",
        preset: "admin",
        password: "TestPass1!",
      }).success,
    ).toBe(true);
  });

  test.each([
    ["too short", "Aa1!bc"],
    ["missing uppercase", "testpass1!"],
    ["missing lowercase", "TESTPASS1!"],
    ["missing number", "TestPass!!"],
    ["missing non-letter/digit", "TestPass123"],
  ])("rejects a password that is %s", (_reason, password) => {
    expect(accountPasswordSchema.safeParse({ password }).success).toBe(false);
  });
});
