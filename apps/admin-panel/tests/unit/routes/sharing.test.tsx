import { buildAppNavigationItems } from "@routes/navigation";
import { sharingRoutes } from "@routes/sharing/routes";
import { describe, expect, it } from "vitest";

const deny = (): boolean => false;

describe("sharing routes", () => {
  it.each([
    "/sharing",
    "/sharing/cifs",
    "/sharing/cifs/shares",
    "/sharing/cifs/users",
    "/sharing/nfs",
  ])("registers %s", (path) => {
    expect(sharingRoutes.some((route) => route.path === path)).toBe(true);
  });

  it("shows both protocols to administrators", () => {
    const navigation = buildAppNavigationItems({
      requireAdmin: () => true,
      requireOperator: deny,
      requireSecurity: deny,
    });
    expect(
      navigation.find((item) => item.path === "/sharing")?.children?.map((item) => item.path),
    ).toEqual(["/sharing/cifs", "/sharing/nfs"]);
  });

  it("nests the Shares and Users links under CIFS", () => {
    const navigation = buildAppNavigationItems({
      requireAdmin: () => true,
      requireOperator: deny,
      requireSecurity: deny,
    });
    const sharing = navigation.find((item) => item.path === "/sharing");
    const cifs = sharing?.children?.find((item) => item.path === "/sharing/cifs");

    expect(cifs?.children?.map((item) => item.path)).toEqual([
      "/sharing/cifs/shares",
      "/sharing/cifs/users",
    ]);
  });

  it("shows CIFS sharing to non-administrators", () => {
    const navigation = buildAppNavigationItems({
      requireAdmin: deny,
      requireOperator: deny,
      requireSecurity: deny,
    });
    expect(
      navigation.find((item) => item.path === "/sharing")?.children?.map((item) => item.path),
    ).toEqual(["/sharing/cifs"]);
  });
});
