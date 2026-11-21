import { createContext, useContext } from "react";
import type { AccountGroup, AccountUser } from "./schemas";

/** Account state and validated host mutations supplied by AccountsProvider. */
export type AccountsContextValue = {
  users: AccountUser[];
  groups: AccountGroup[];
  loading: boolean;
  error: string;
  refresh: () => Promise<void>;
  create: (input: {
    name: string;
    full_name: string;
    preset: "user" | "admin" | "security";
    password: string;
  }) => Promise<void>;
  remove: (name: string) => Promise<void>;
  replaceGroups: (name: string, groups: string[]) => Promise<void>;
  setPassword: (name: string, password: string) => Promise<void>;
};

/** Holds the account API state outside the presentation components. */
export const AccountsContext = createContext<AccountsContextValue | null>(null);

/** Returns the account API state within AccountsProvider. */
export const useAccounts = (): AccountsContextValue => {
  const context = useContext(AccountsContext);
  if (!context) throw new Error("AccountsProvider is required");
  return context;
};
