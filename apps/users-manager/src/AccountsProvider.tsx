import type { PropsWithChildren, ReactElement } from "react";
import { AccountsContext } from "./accounts-context";
import { apiRequest } from "./api";
import {
  accountCreateSchema,
  accountGroupsSchema,
  accountNameSchema,
  accountPasswordSchema,
} from "./schemas";
import { useAccountsInventory } from "./useAccountsInventory";

/** Owns validated account API actions and inventory state for Accounts pages. */
export const AccountsProvider = ({ children }: PropsWithChildren): ReactElement => {
  const { users, groups, loading, error, refresh } = useAccountsInventory();

  const create = async (input: {
    name: string;
    full_name: string;
    preset: "user" | "admin" | "security";
    password: string;
  }) => {
    const response = await apiRequest("/api/users", "POST", accountCreateSchema.parse(input));
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    await refresh();
  };
  const remove = async (name: string) => {
    const response = await apiRequest(`/api/users/${accountNameSchema.parse(name)}`, "DELETE");
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    await refresh();
  };
  const replaceGroups = async (name: string, selected: string[]) => {
    const response = await apiRequest(
      `/api/users/${accountNameSchema.parse(name)}/groups`,
      "PUT",
      accountGroupsSchema.parse({ groups: selected }),
    );
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    await refresh();
  };
  const setPassword = async (name: string, password: string) => {
    const response = await apiRequest(
      `/api/users/${accountNameSchema.parse(name)}/password`,
      "PUT",
      accountPasswordSchema.parse({ password }),
    );
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
  };

  return (
    <AccountsContext.Provider
      value={{ users, groups, loading, error, refresh, create, remove, replaceGroups, setPassword }}
    >
      {children}
    </AccountsContext.Provider>
  );
};
