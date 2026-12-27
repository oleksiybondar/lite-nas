import { useCallback, useEffect, useState } from "react";
import { apiRequest } from "./api";
import { type AccountGroup, type AccountUser, accountsInventorySchema } from "./schemas";

/** Loads and validates the host account inventory for AccountsProvider. */
export const useAccountsInventory = () => {
  const [users, setUsers] = useState<AccountUser[]>([]);
  const [groups, setGroups] = useState<AccountGroup[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const refresh = useCallback(async () => {
    setLoading(true);
    try {
      const response = await apiRequest("/api/users");
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const inventory = accountsInventorySchema.parse(await response.json()).data;
      setUsers(inventory.users);
      setGroups(inventory.groups);
      setError("");
    } catch {
      setError("load");
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => {
    void refresh();
  }, [refresh]);
  return { users, groups, loading, error, refresh };
};
