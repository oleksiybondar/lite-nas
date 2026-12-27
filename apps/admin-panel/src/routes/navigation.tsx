import type { RbacContextValue } from "@dto/rbac/rbac";
import { alertCategoryTitles } from "@helpers/alerts";
import AltRouteIcon from "@mui/icons-material/AltRoute";
import AppsRoundedIcon from "@mui/icons-material/AppsRounded";
import BackupRoundedIcon from "@mui/icons-material/BackupRounded";
import CoronavirusIcon from "@mui/icons-material/Coronavirus";
import DashboardRoundedIcon from "@mui/icons-material/DashboardRounded";
import DeveloperBoardRoundedIcon from "@mui/icons-material/DeveloperBoardRounded";
import DeviceThermostatRoundedIcon from "@mui/icons-material/DeviceThermostatRounded";
import DnsRoundedIcon from "@mui/icons-material/DnsRounded";
import FactCheckIcon from "@mui/icons-material/FactCheck";
import FolderOpenIcon from "@mui/icons-material/FolderOpen";
import GroupsIcon from "@mui/icons-material/Groups";
import ImageRoundedIcon from "@mui/icons-material/ImageRounded";
import LanRoundedIcon from "@mui/icons-material/LanRounded";
import ManageAccountsRoundedIcon from "@mui/icons-material/ManageAccountsRounded";
import MemoryIcon from "@mui/icons-material/Memory";
import MemoryRoundedIcon from "@mui/icons-material/MemoryRounded";
import MiscellaneousServicesIcon from "@mui/icons-material/MiscellaneousServices";
import MonitorHeartRoundedIcon from "@mui/icons-material/MonitorHeartRounded";
import NotificationImportantIcon from "@mui/icons-material/NotificationImportant";
import NotificationsRoundedIcon from "@mui/icons-material/NotificationsRounded";
import PaletteRoundedIcon from "@mui/icons-material/PaletteRounded";
import PeopleAltIcon from "@mui/icons-material/PeopleAlt";
import PhotoLibraryIcon from "@mui/icons-material/PhotoLibrary";
import PrecisionManufacturingIcon from "@mui/icons-material/PrecisionManufacturing";
import PrivacyTipIcon from "@mui/icons-material/PrivacyTip";
import RouterOutlinedIcon from "@mui/icons-material/RouterOutlined";
import SecurityIcon from "@mui/icons-material/Security";
import SettingsRoundedIcon from "@mui/icons-material/SettingsRounded";
import SpeedRoundedIcon from "@mui/icons-material/SpeedRounded";
import StorageRoundedIcon from "@mui/icons-material/StorageRounded";
import SupervisorAccountIcon from "@mui/icons-material/SupervisorAccount";
import TableRowsIcon from "@mui/icons-material/TableRows";
import TerminalIcon from "@mui/icons-material/Terminal";
import TuneRoundedIcon from "@mui/icons-material/TuneRounded";
import UsbIcon from "@mui/icons-material/Usb";
import { canManageNetworking } from "@routes/networking/access";
import type { ReactNode } from "react";

/**
 * Page item rendered in the protected dashboard sidebar.
 */
export type AppNavigationPageItem = {
  /**
   * Optional child page items shown under this item.
   */
  children?: AppNavigationPageItem[];
  /**
   * Icon rendered before the item label.
   */
  icon?: ReactNode;
  /**
   * Stable label shown in the sidebar.
   */
  title: string;
  /**
   * Route path represented by this navigation item.
   */
  path: string;
};

/**
 * Item supported by the protected dashboard navigation model.
 */
export type AppNavigationItem = AppNavigationPageItem;

/**
 * RBAC guards used when building role-aware dashboard navigation.
 */
export type AppNavigationRbac = Pick<RbacContextValue, "requireOperator" | "requireSecurity"> &
  Partial<Pick<RbacContextValue, "requireAdmin" | "requireDocker" | "roles">>;

/**
 * RBAC fallback used by static navigation tests and anonymous states.
 */
const denyAllNavigationRbac: AppNavigationRbac = {
  requireOperator: () => false,
  requireSecurity: () => false,
};

/**
 * Sidebar navigation for authenticated admin-panel routes.
 *
 * The shape intentionally mirrors Toolpad Core navigation concepts so the
 * Material-only draft can be replaced by `DashboardLayout` later without
 * changing route ownership.
 */
export const buildAppNavigationItems = (
  rbac: AppNavigationRbac,
  momentsAvailable = false,
): AppNavigationItem[] => {
  const { requireOperator, requireSecurity, requireAdmin, requireDocker } = rbac;
  return [
    buildDashboardNavigationItem(),
    buildApplicationsNavigationItem(momentsAvailable),
    ...buildAlertsNavigationItems({ requireOperator, requireSecurity }),
    ...buildAccountsNavigationItems(requireSecurity, requireAdmin),
    buildSystemNavigationItem(requireAdmin),
    ...buildStorageNavigationItems(requireAdmin),
    ...buildNetworkingNavigationItems(rbac.roles),
    {
      icon: <FolderOpenIcon />,
      path: "/sharing",
      title: "Sharing",
      children: [
        {
          icon: <FolderOpenIcon />,
          path: "/sharing/cifs",
          title: "CIFS",
          children: [
            { icon: <FolderOpenIcon />, path: "/sharing/cifs/shares", title: "Shares" },
            { icon: <PeopleAltIcon />, path: "/sharing/cifs/users", title: "Users" },
          ],
        },
        ...(requireAdmin?.()
          ? [{ icon: <DnsRoundedIcon />, path: "/sharing/nfs", title: "NFS" }]
          : []),
      ],
    },
    ...buildContainersNavigationItems(requireDocker),
    ...buildSecurityNavigationItems(
      requireSecurity() || Boolean(requireAdmin?.()),
      Boolean(requireAdmin?.()),
    ),
    ...(requireAdmin?.()
      ? [{ icon: <BackupRoundedIcon />, path: "/backup-restore", title: "Backup and restore" }]
      : []),
  ];
};

/** Shows account management routes to security users and administrators. */
const buildAccountsNavigationItems = (
  isSecurity: AppNavigationRbac["requireSecurity"],
  isAdmin: AppNavigationRbac["requireAdmin"],
): AppNavigationItem[] => {
  if (!isSecurity() && !isAdmin?.()) return [];
  return [
    {
      icon: <SupervisorAccountIcon />,
      path: "/accounts",
      title: "Accounts",
      children: [
        { icon: <PeopleAltIcon />, path: "/accounts/users", title: "Users" },
        {
          icon: <ManageAccountsRoundedIcon />,
          path: "/accounts/system-users",
          title: "System users",
        },
        { icon: <GroupsIcon />, path: "/accounts/groups", title: "Groups" },
      ],
    },
  ];
};

/** Adds host ZFS management under Storage for administrators. */
const buildStorageNavigationItems = (
  isAdmin: AppNavigationRbac["requireAdmin"],
): AppNavigationItem[] =>
  isAdmin?.()
    ? [
        {
          icon: <StorageRoundedIcon />,
          path: "/storage",
          title: "Storage",
          children: [
            {
              icon: <StorageRoundedIcon />,
              path: "/storage/zfs",
              title: "ZFS",
              children: [
                { icon: <StorageRoundedIcon />, path: "/storage/zfs/pools", title: "Pools" },
                { icon: <FolderOpenIcon />, path: "/storage/zfs/datasets", title: "Datasets" },
                { icon: <StorageRoundedIcon />, path: "/storage/zfs/volumes", title: "Volumes" },
                {
                  icon: <StorageRoundedIcon />,
                  path: "/storage/zfs/snapshots",
                  title: "Snapshots",
                },
              ],
            },
          ],
        },
      ]
    : [];

/** Adds a networking branch for principals who can call the host managers. */
const buildNetworkingNavigationItems = (roles: AppNavigationRbac["roles"]): AppNavigationItem[] =>
  canManageNetworking(roles)
    ? [
        {
          icon: <DnsRoundedIcon />,
          path: "/networking",
          title: "Networking",
          children: [
            { icon: <AltRouteIcon />, path: "/networking/routes", title: "Routes" },
            { icon: <SecurityIcon />, path: "/networking/firewall", title: "Firewall" },
          ],
        },
      ]
    : [];

/** Adds Docker inventory pages under the Docker root for host group members. */
const buildContainersNavigationItems = (
  canManageDocker: AppNavigationRbac["requireDocker"],
): AppNavigationItem[] =>
  canManageDocker?.()
    ? [
        {
          children: [
            {
              icon: <DeveloperBoardRoundedIcon />,
              path: "/containers/containers",
              title: "Containers",
            },
            { icon: <ImageRoundedIcon />, path: "/containers/images", title: "Images" },
            { icon: <LanRoundedIcon />, path: "/containers/networks", title: "Docker Networks" },
            { icon: <RouterOutlinedIcon />, path: "/containers/topology", title: "Topology" },
          ],
          icon: <DeveloperBoardRoundedIcon />,
          path: "/containers",
          title: "Containers",
        },
      ]
    : [];

/** Adds separately served applications under the Applications category. */
const buildApplicationsNavigationItem = (momentsAvailable: boolean): AppNavigationItem => ({
  children: [
    { icon: <FolderOpenIcon />, path: "/applications/file-explorer", title: "File Explorer" },
    ...(momentsAvailable
      ? [{ icon: <PhotoLibraryIcon />, path: "/applications/moments", title: "Moments" }]
      : []),
  ],
  icon: <AppsRoundedIcon />,
  path: "/applications",
  title: "Applications",
});

/**
 * Builds the dashboard root navigation entry.
 */
const buildDashboardNavigationItem = (): AppNavigationItem => {
  return {
    icon: <DashboardRoundedIcon />,
    path: "/",
    title: "Dashboard",
  };
};

/**
 * Builds the alerts root navigation entry when at least one alerts domain is visible.
 */
const buildAlertsNavigationItems = ({
  requireOperator,
  requireSecurity,
}: AppNavigationRbac): AppNavigationItem[] => {
  const domainItems = [
    buildSystemAlertsNavigationItem(requireOperator),
    buildSecurityAlertsNavigationItem(requireSecurity),
  ].filter((item): item is AppNavigationItem => item !== null);

  if (domainItems.length === 0) {
    return [];
  }

  return [
    {
      children: domainItems,
      icon: <NotificationsRoundedIcon />,
      path: "/alerts",
      title: "Alerts",
    },
  ];
};

/**
 * Builds the system alerts navigation branch when operator access is allowed.
 */
const buildSystemAlertsNavigationItem = (
  requireOperator: AppNavigationRbac["requireOperator"],
): AppNavigationItem | null => {
  if (!requireOperator()) {
    return null;
  }

  return {
    children: buildAlertStatusNavigationItems("/alerts/system"),
    icon: <MemoryIcon />,
    path: "/alerts/system",
    title: "System",
  };
};

/**
 * Builds the security alerts navigation branch when security access is allowed.
 */
const buildSecurityAlertsNavigationItem = (
  requireSecurity: AppNavigationRbac["requireSecurity"],
): AppNavigationItem | null => {
  if (!requireSecurity()) {
    return null;
  }

  return {
    children: buildAlertStatusNavigationItems("/alerts/security"),
    icon: <SecurityIcon />,
    path: "/alerts/security",
    title: "Security",
  };
};

/**
 * Builds the shared status pages nested under one alerts domain.
 */
const buildAlertStatusNavigationItems = (domainPath: string): AppNavigationItem[] => {
  return [
    {
      icon: <NotificationImportantIcon />,
      path: `${domainPath}/active-unacknowledged`,
      title: alertCategoryTitles["active-unacknowledged"],
    },
    {
      icon: <PrivacyTipIcon />,
      path: `${domainPath}/active`,
      title: alertCategoryTitles.active,
    },
    {
      icon: <NotificationImportantIcon />,
      path: `${domainPath}/unacknowledged`,
      title: alertCategoryTitles.unacknowledged,
    },
    {
      icon: <TableRowsIcon />,
      path: `${domainPath}/all`,
      title: alertCategoryTitles.all,
    },
  ];
};

/**
 * Builds the system metrics and sensors navigation branch.
 */
const buildSystemNavigationItem = (
  isAdmin: AppNavigationRbac["requireAdmin"],
): AppNavigationItem => {
  return {
    children: [
      buildPerformanceNavigationItem(),
      ...buildProcessesNavigationItems(),
      buildSensorsNavigationItem(),
      ...(isAdmin?.()
        ? [
            {
              icon: <MonitorHeartRoundedIcon />,
              path: "/system/service-monitoring",
              title: "Service monitoring",
            },
            {
              icon: <PrecisionManufacturingIcon />,
              path: "/system/automation",
              title: "Automation",
            },
          ]
        : []),
    ],
    icon: <MemoryRoundedIcon />,
    path: "/system",
    title: "System",
  };
};

/**
 * Builds the system performance navigation branch.
 */
const buildPerformanceNavigationItem = (): AppNavigationItem => {
  return {
    children: [
      {
        icon: <MemoryRoundedIcon />,
        path: "/system/performance/system",
        title: "System",
      },
      {
        icon: <DnsRoundedIcon />,
        path: "/system/performance/network",
        title: "Network",
      },
      {
        icon: <StorageRoundedIcon />,
        path: "/system/performance/disk",
        title: "Disk",
      },
      {
        icon: <StorageRoundedIcon />,
        path: "/system/performance/zfs",
        title: "ZFS",
      },
    ],
    icon: <SpeedRoundedIcon />,
    path: "/system/performance",
    title: "Performance",
  };
};

/**
 * Builds the Raspberry Pi sensors navigation branch.
 */
const buildSensorsNavigationItem = (): AppNavigationItem => ({
  icon: <DeviceThermostatRoundedIcon />,
  path: "/system/sensors",
  title: "Sensors",
});

/**
 * Builds direct navigation items for process and service telemetry pages.
 */
const buildProcessesNavigationItems = (): AppNavigationItem[] => [
  {
    icon: <TerminalIcon />,
    path: "/system/processes",
    title: "Processes",
  },
  {
    icon: <MiscellaneousServicesIcon />,
    path: "/system/services",
    title: "Services",
  },
];

/** Builds the top-level logging navigation for security officers and administrators. */
const buildLoggingNavigationItem = (): AppNavigationItem => ({
  icon: <TableRowsIcon />,
  path: "/logging",
  title: "Logging",
  children: [
    { icon: <TableRowsIcon />, path: "/logging/journal", title: "Journal" },
    { icon: <FolderOpenIcon />, path: "/logging/files", title: "Log Files" },
    { icon: <FactCheckIcon />, path: "/logging/automated-audit", title: "Automated Audit" },
  ],
});

/** Returns the logging and security branches when the user can access security features. */
const buildSecurityNavigationItems = (allowed: boolean, isAdmin: boolean): AppNavigationItem[] => {
  if (!allowed) return [];
  return [
    buildLoggingNavigationItem(),
    {
      children: [
        {
          icon: <SupervisorAccountIcon />,
          path: "/security/sessions",
          title: "Sessions",
          children: [
            {
              icon: <SupervisorAccountIcon />,
              path: "/security/sessions/loginctl",
              title: "Loginctl",
            },
            ...(isAdmin
              ? [
                  {
                    icon: <SupervisorAccountIcon />,
                    path: "/security/sessions/litenas-auth",
                    title: "LiteNAS Auth",
                  },
                ]
              : []),
          ],
        },
        { icon: <UsbIcon />, path: "/security/usb-devices", title: "USBDevices" },
        { icon: <SecurityIcon />, path: "/security/integrity", title: "Integrity" },
        { icon: <CoronavirusIcon />, path: "/security/antivirus", title: "Antivirus" },
        {
          icon: <PrecisionManufacturingIcon />,
          path: "/security/automation",
          title: "Automation",
        },
      ],
      icon: <SecurityIcon />,
      path: "/security",
      title: "Security",
    },
  ];
};

/**
 * Default admin navigation used in static selection logic and tests.
 */
export const appNavigationItems: AppNavigationItem[] =
  buildAppNavigationItems(denyAllNavigationRbac);

/**
 * Sidebar navigation for the authenticated preferences area.
 */
export const preferencesNavigationItems: AppNavigationItem[] = [
  {
    icon: <TuneRoundedIcon />,
    path: "/preferences",
    title: "Preferences",
  },
  {
    icon: <ManageAccountsRoundedIcon />,
    path: "/preferences/profile",
    title: "User profile",
  },
  {
    icon: <SecurityIcon />,
    path: "/preferences/security",
    title: "Security",
  },
  {
    children: [
      {
        icon: <PaletteRoundedIcon />,
        path: "/preferences/application/theme",
        title: "Theme",
      },
      {
        icon: <TableRowsIcon />,
        path: "/preferences/application/logging",
        title: "Logging",
      },
      {
        icon: <MonitorHeartRoundedIcon />,
        path: "/preferences/application/monitoring",
        title: "Monitoring",
      },
      {
        icon: <StorageRoundedIcon />,
        path: "/preferences/application/zfs",
        title: "ZFS",
      },
      {
        icon: <AppsRoundedIcon />,
        path: "/preferences/application/containers",
        title: "Containers",
      },
    ],
    icon: <SettingsRoundedIcon />,
    path: "/preferences/application",
    title: "Application settings",
  },
];

/**
 * Returns the sidebar tree that owns the current URL.
 */
export const resolveNavigationItems = (
  pathname: string,
  rbac: AppNavigationRbac = denyAllNavigationRbac,
  momentsAvailable = false,
): AppNavigationItem[] => {
  if (pathname === "/preferences" || pathname.startsWith("/preferences/")) {
    return preferencesNavigationItems;
  }

  if (
    !momentsAvailable &&
    !rbac.requireOperator() &&
    !rbac.requireSecurity() &&
    !rbac.requireAdmin?.() &&
    !rbac.requireDocker?.() &&
    !canManageNetworking(rbac.roles)
  ) {
    return appNavigationItems;
  }

  return buildAppNavigationItems(rbac, momentsAvailable);
};

/**
 * Resolves the deepest navigation path that should appear selected for a URL.
 */
export const resolveSelectedNavigationPath = (
  pathname: string,
  items: AppNavigationItem[] = appNavigationItems,
): string | null => {
  const pages = flattenNavigationPages(items);
  const matchingPages = pages.filter((item) => {
    return pathname === item.path || pathname.startsWith(`${item.path}/`);
  });

  if (matchingPages.length === 0) {
    return null;
  }

  const [selectedPage] = matchingPages.sort(
    (first, second) => second.path.length - first.path.length,
  );

  return selectedPage?.path ?? null;
};

/**
 * Flattens nested sidebar navigation into clickable page items.
 */
const flattenNavigationPages = (items: AppNavigationItem[]): AppNavigationPageItem[] => {
  return items.flatMap((item) => {
    return [item, ...flattenNavigationPages(item.children ?? [])];
  });
};
