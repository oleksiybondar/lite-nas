import { buildAppNavigationItems, resolveSelectedNavigationPath } from "@routes/navigation";
import { networkingRoutes } from "@routes/networking/routes";
import { describe, expect, it } from "vitest";

const deny = () => false;

describe("Networking navigation", () => {
  it.each(["/networking/routes", "/networking/firewall"])(
    "registers and selects %s for sudo operators",
    (path) => {
      const items = buildAppNavigationItems({
        requireOperator: deny,
        requireSecurity: deny,
        roles: ["sudo"],
      });
      expect(networkingRoutes.some((route) => route.path === path)).toBe(true);
      expect(resolveSelectedNavigationPath(path, items)).toBe(path);
    },
  );

  it("hides Networking from administrators without sudo", () => {
    const items = buildAppNavigationItems({
      requireAdmin: () => true,
      requireOperator: deny,
      requireSecurity: deny,
      roles: ["admin"],
    });
    expect(items.some((item) => item.path === "/networking")).toBe(false);
  });
});
