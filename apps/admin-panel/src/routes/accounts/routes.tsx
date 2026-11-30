import { AccountsPage } from "@pages/AccountsPage";
import type { RouteObject } from "react-router-dom";

/** Accounts routes for administrators and security officers. */
export const accountsRoutes: RouteObject[] = [
  { element: <AccountsPage view="overview" />, path: "/accounts" },
  { element: <AccountsPage view="users" />, path: "/accounts/users" },
  { element: <AccountsPage view="system-users" />, path: "/accounts/system-users" },
  { element: <AccountsPage view="groups" />, path: "/accounts/groups" },
];
