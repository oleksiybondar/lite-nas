import { accountsRoutes } from "@routes/accounts/routes";
import { containersRoutes } from "@routes/containers/routes";
import {
  appNavigationItems,
  buildAppNavigationItems,
  preferencesNavigationItems,
  resolveNavigationItems,
  resolveSelectedNavigationPath,
} from "@routes/navigation";
import { storageRoutes } from "@routes/storage/routes";
import { systemRoutes } from "@routes/system/routes";

describe("Storage routes", () => {
  test.each([
    "/storage",
    "/storage/zfs",
    "/storage/zfs/pools",
    "/storage/zfs/datasets",
    "/storage/zfs/volumes",
    "/storage/zfs/snapshots",
  ])("owns %s", (path) => {
    expect(storageRoutes.some((route) => route.path === path)).toBe(true);
  });

  test("shows the ZFS branch to administrators", () => {
    const items = buildAppNavigationItems({
      requireOperator: () => false,
      requireSecurity: () => false,
      requireAdmin: () => true,
    });
    expect(
      items
        .find((item) => item.path === "/storage")
        ?.children?.[0]?.children?.map((item) => item.path),
    ).toEqual([
      "/storage/zfs/pools",
      "/storage/zfs/datasets",
      "/storage/zfs/volumes",
      "/storage/zfs/snapshots",
    ]);
  });

  test("hides Storage from non-administrators", () => {
    const items = buildAppNavigationItems({
      requireOperator: () => true,
      requireSecurity: () => false,
      requireAdmin: () => false,
    });
    expect(items.some((item) => item.path === "/storage")).toBe(false);
  });
});

describe("Accounts routes", () => {
  test.each(["/accounts", "/accounts/users", "/accounts/system-users", "/accounts/groups"])(
    "owns %s",
    (path) => {
      expect(accountsRoutes.some((route) => route.path === path)).toBe(true);
    },
  );

  test("shows Accounts to security officers", () => {
    const items = buildAppNavigationItems({
      requireOperator: () => false,
      requireSecurity: () => true,
      requireAdmin: () => false,
    });
    expect(
      items.find((item) => item.path === "/accounts")?.children?.map((item) => item.path),
    ).toEqual(["/accounts/users", "/accounts/system-users", "/accounts/groups"]);
  });

  test("hides Accounts from operators", () => {
    const items = buildAppNavigationItems({
      requireOperator: () => true,
      requireSecurity: () => false,
      requireAdmin: () => false,
    });
    expect(items.some((item) => item.path === "/accounts")).toBe(false);
  });
});

describe("resolveSelectedNavigationPath", () => {
  test.each([
    { pathname: "/", selectedPath: "/" },
    { pathname: "/system", selectedPath: "/system" },
    { pathname: "/system/performance", selectedPath: "/system/performance" },
    { pathname: "/system/processes", selectedPath: "/system/processes" },
    {
      pathname: "/security/sessions",
      selectedPath: "/security/sessions",
      items: buildAppNavigationItems({ requireOperator: () => false, requireSecurity: () => true }),
    },
    { pathname: "/system/sensors", selectedPath: "/system/sensors" },
    { pathname: "/system/performance/network", selectedPath: "/system/performance/network" },
    { pathname: "/system/processes/processes", selectedPath: "/system/processes/processes" },
    { pathname: "/system/processes/services/logs", selectedPath: "/system/processes/services" },
    {
      pathname: "/containers/images",
      selectedPath: "/containers/images",
      items: buildAppNavigationItems({
        requireOperator: () => false,
        requireSecurity: () => false,
        requireDocker: () => true,
      }),
    },
    { pathname: "/system/sensors/temperature", selectedPath: "/system/sensors" },
    {
      pathname: "/system/sensors/temperature/history",
      selectedPath: "/system/sensors",
    },
    {
      pathname: "/preferences/application/theme",
      selectedPath: "/preferences/application/theme",
      items: preferencesNavigationItems,
    },
    {
      pathname: "/preferences/application/monitoring",
      selectedPath: "/preferences/application/monitoring",
      items: preferencesNavigationItems,
    },
    {
      pathname: "/preferences/application/monitoring/processes",
      selectedPath: "/preferences/application/monitoring",
      items: preferencesNavigationItems,
    },
    { pathname: "/preferences", selectedPath: null },
    { pathname: "/missing", selectedPath: null },
  ])("maps $pathname to $selectedPath", ({ items, pathname, selectedPath }) => {
    expect(resolveSelectedNavigationPath(pathname, items)).toBe(selectedPath);
  });
});

describe("containers routes", () => {
  test("owns a top-level Containers URL", () => {
    expect(containersRoutes.some((route) => route.path === "/containers")).toBe(true);
  });

  test("preserves the former System URL as a redirect route", () => {
    const route = systemRoutes.find((item) => item.path === "/system/containers");
    expect(route?.element).toMatchObject({ props: { replace: true, to: "/containers" } });
  });

  test.each(["/containers/containers", "/containers/images", "/containers/networks"])(
    "owns the %s inventory URL",
    (path) => {
      expect(containersRoutes.some((route) => route.path === path)).toBe(true);
    },
  );
});

describe("resolveNavigationItems", () => {
  test("shows container navigation for docker members", () => {
    const items = resolveNavigationItems("/containers", {
      requireOperator: () => false,
      requireSecurity: () => false,
      requireDocker: () => true,
    });
    expect(items.some((item) => item.path === "/containers")).toBe(true);
  });
  test("shows the Docker inventory pages for docker members", () => {
    const items = buildAppNavigationItems({
      requireOperator: () => false,
      requireSecurity: () => false,
      requireDocker: () => true,
    });
    expect(
      items.find((item) => item.path === "/containers")?.children?.map((item) => item.path),
    ).toEqual(["/containers/containers", "/containers/images", "/containers/networks"]);
  });
  test("keeps Containers outside the System branch", () => {
    const items = buildAppNavigationItems({
      requireOperator: () => false,
      requireSecurity: () => false,
      requireDocker: () => true,
    });
    const system = items.find((item) => item.path === "/system");
    expect(system?.children?.some((item) => item.path === "/containers")).toBe(false);
  });

  test("uses preferences navigation for preferences routes", () => {
    expect(resolveNavigationItems("/preferences/profile")).toBe(preferencesNavigationItems);
  });

  test("keeps application settings children in preferences navigation", () => {
    const routePaths = JSON.stringify(resolveNavigationItems("/preferences/application/theme"));

    expect(routePaths).toContain("/preferences/application/theme");
    expect(routePaths).toContain("/preferences/application/monitoring");
  });

  test("uses admin navigation for dashboard routes", () => {
    expect(resolveNavigationItems("/system")).toBe(appNavigationItems);
  });
});

describe("appNavigationItems", () => {
  test("contains Raspberry Pi sensor routes", () => {
    const routePaths = JSON.stringify(appNavigationItems);

    expect(routePaths).toContain("/system/processes/processes");
    expect(routePaths).toContain("/system/processes/services");
    expect(routePaths).toContain("/system/sensors");
  });
});

describe("buildAppNavigationItems", () => {
  test("adds only the operator alerts branch for operator visibility", () => {
    const routePaths = JSON.stringify(
      buildAppNavigationItems({
        requireOperator: () => true,
        requireSecurity: () => false,
      }),
    );

    expect(routePaths).toContain("/alerts/system/unacknowledged");
    expect(routePaths).not.toContain("/alerts/security/unacknowledged");
  });

  test("adds both alerts branches when both guards pass", () => {
    const routePaths = JSON.stringify(
      buildAppNavigationItems({
        requireOperator: () => true,
        requireSecurity: () => true,
      }),
    );

    expect(routePaths).toContain("/alerts/system/active");
    expect(routePaths).toContain("/alerts/security/active");
    expect(routePaths).toContain("/alerts/system/all");
    expect(routePaths).toContain("/alerts/security/all");
  });
});

// biome-ignore lint/complexity/noExcessiveLinesPerFunction: Each case checks one role-specific navigation rule.
describe("sessions navigation", () => {
  test("places the journal, file viewer, and audit under Logging for security officers", () => {
    const logging = buildAppNavigationItems({
      requireOperator: () => false,
      requireSecurity: () => true,
    }).find((item) => item.path === "/logging");
    expect(logging?.children?.map((item) => item.path)).toEqual([
      "/logging/journal",
      "/logging/files",
      "/logging/automated-audit",
    ]);
  });

  test("shows sessions to security officers", () => {
    const paths = JSON.stringify(
      buildAppNavigationItems({ requireOperator: () => false, requireSecurity: () => true }, false),
    );
    expect(paths).toContain('"path":"/security/sessions"');
  });

  test("shows loginctl sessions to security officers", () => {
    const paths = JSON.stringify(
      buildAppNavigationItems({ requireOperator: () => false, requireSecurity: () => true }, false),
    );
    expect(paths).toContain('"path":"/security/sessions/loginctl"');
  });

  test("hides LiteNAS Auth sessions from security officers", () => {
    const paths = JSON.stringify(
      buildAppNavigationItems({ requireOperator: () => false, requireSecurity: () => true }, false),
    );
    expect(paths).not.toContain("/security/sessions/litenas-auth");
  });

  test("shows sessions to administrators", () => {
    const paths = JSON.stringify(
      buildAppNavigationItems(
        {
          requireOperator: () => false,
          requireSecurity: () => false,
          requireAdmin: () => true,
        },
        false,
      ),
    );
    expect(paths).toContain('"path":"/security/sessions"');
  });

  test("shows LiteNAS Auth sessions to administrators", () => {
    const paths = JSON.stringify(
      buildAppNavigationItems(
        { requireOperator: () => false, requireSecurity: () => false, requireAdmin: () => true },
        false,
      ),
    );
    expect(paths).toContain('"path":"/security/sessions/litenas-auth"');
  });

  test("hides sessions from users without security access", () => {
    const paths = JSON.stringify(
      buildAppNavigationItems({ requireOperator: () => true, requireSecurity: () => false }, false),
    );
    expect(paths).not.toContain("/security/sessions");
  });

  test("places sessions under the top-level Security section", () => {
    const items = buildAppNavigationItems({
      requireOperator: () => false,
      requireSecurity: () => true,
    });
    expect(items.find((item) => item.path === "/security")?.children?.[0]?.path).toBe(
      "/security/sessions",
    );
  });
});
