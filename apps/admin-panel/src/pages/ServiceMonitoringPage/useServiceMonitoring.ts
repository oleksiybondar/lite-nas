import { useApi } from "@hooks/useApi";
import { useLanguage } from "@lite-nas/language";
import { managementActionResponseSchema } from "@schemas/management/management-action";
import {
  type SystemServiceInventoryItem,
  systemServiceInventoryResponseSchema,
  type WatchdogTarget,
  watchdogTargetsResponseSchema,
  watchdogTargetsUpdateSchema,
} from "@schemas/management/service-watchdog";
import type { Dispatch, SetStateAction } from "react";
import { useCallback, useEffect, useMemo, useState } from "react";

type RecoveryChoice = "" | "enabled" | "disabled";
type DesiredStateChoice = "" | "running" | "stopped";
type Api = ReturnType<typeof useApi>;
type GetLabel = ReturnType<typeof useLanguage>["getLabel"];
type TargetsUpdater = (update: (current: WatchdogTarget[]) => WatchdogTarget[]) => void;
type SavedSetter = (saved: boolean) => void;

interface ConfigurationState {
  inventory: SystemServiceInventoryItem[];
  targets: WatchdogTarget[];
  savedTargets: WatchdogTarget[];
  loading: boolean;
  saving: boolean;
  error: string;
  saved: boolean;
}

interface TargetDraftState {
  selectedService: SystemServiceInventoryItem | null;
  selectedState: DesiredStateChoice;
  selectedRecovery: RecoveryChoice;
}

interface ApplyConfigurationOptions {
  put: Api["put"];
  targets: WatchdogTarget[];
  savedTargets: WatchdogTarget[];
  saving: boolean;
  getLabel: GetLabel;
  setData: Dispatch<SetStateAction<ConfigurationState>>;
}

/**
 * Loads service inventory and Watchdog targets from their authenticated APIs.
 */
const fetchWatchdogConfiguration = async (
  get: Api["get"],
): Promise<{ inventory: SystemServiceInventoryItem[]; targets: WatchdogTarget[] }> => {
  const [serviceResponse, targetResponse] = await Promise.all([
    get("/api/services").execute(),
    get("/api/services/watchdog").execute(),
  ]);
  if (!serviceResponse.ok || !targetResponse.ok) throw new Error("load failed");
  const inventory = systemServiceInventoryResponseSchema.parse(await serviceResponse.json()).data;
  const targets = watchdogTargetsResponseSchema
    .parse(await targetResponse.json())
    .data.map((target) => ({ ...target, expected_enablement: target.expected_enablement ?? "" }));
  return { inventory, targets };
};

/**
 * Persists the complete target policy and verifies the restart-backed response.
 */
const saveWatchdogConfiguration = async (
  put: Api["put"],
  targets: WatchdogTarget[],
): Promise<void> => {
  const payload = watchdogTargetsUpdateSchema.parse({ targets });
  const response = await put("/api/services/watchdog", payload).execute();
  if (!response.ok || !managementActionResponseSchema.parse(await response.json()).completed) {
    throw new Error("update failed");
  }
};

/**
 * Coordinates loading, editing, and applying the persisted Watchdog target list.
 */
const useWatchdogConfiguration = (api: Api, getLabel: GetLabel, enabled: boolean) => {
  const [data, setData] = useState<ConfigurationState>({
    inventory: [],
    targets: [],
    savedTargets: [],
    loading: true,
    saving: false,
    error: "",
    saved: false,
  });
  const load = useCallback(async () => {
    await loadConfiguration(api.get, getLabel, setData);
  }, [api.get, getLabel]);
  useEffect(() => {
    if (enabled) void load();
  }, [enabled, load]);
  const apply = useCallback(async () => {
    await applyConfiguration({
      put: api.put,
      targets: data.targets,
      savedTargets: data.savedTargets,
      saving: data.saving,
      getLabel,
      setData,
    });
  }, [api.put, data.targets, data.savedTargets, data.saving, getLabel]);
  return { ...data, setData, apply };
};

/**
 * Fetches configuration and records loading or error state for the page.
 */
const loadConfiguration = async (
  get: Api["get"],
  getLabel: GetLabel,
  setData: Dispatch<SetStateAction<ConfigurationState>>,
): Promise<void> => {
  setData((current) => ({ ...current, loading: true, error: "" }));
  try {
    const configuration = await fetchWatchdogConfiguration(get);
    setData((current) => ({
      ...current,
      ...configuration,
      savedTargets: configuration.targets,
      loading: false,
    }));
  } catch {
    setData((current) => ({
      ...current,
      error: getLabel("admin.watchdog.loadFailed"),
      loading: false,
    }));
  }
};

/**
 * Applies pending target changes and updates the page's success or error state.
 */
const applyConfiguration = async ({
  put,
  targets,
  savedTargets,
  saving,
  getLabel,
  setData,
}: ApplyConfigurationOptions): Promise<void> => {
  if (saving || JSON.stringify(targets) === JSON.stringify(savedTargets)) return;
  setData((current) => ({ ...current, saving: true, error: "", saved: false }));
  try {
    await saveWatchdogConfiguration(put, targets);
    setData((current) => ({ ...current, savedTargets: targets, saved: true }));
  } catch {
    setData((current) => ({ ...current, error: getLabel("admin.watchdog.saveFailed") }));
  } finally {
    setData((current) => ({ ...current, saving: false }));
  }
};

/**
 * Manages the add form and edits to individual monitored-service policies.
 */
const useWatchdogDraft = (setTargets: TargetsUpdater, setSaved: SavedSetter) => {
  const [form, setForm] = useState<TargetDraftState>({
    selectedService: null,
    selectedState: "",
    selectedRecovery: "",
  });
  const resetForm = useCallback(
    () => setForm({ selectedService: null, selectedState: "", selectedRecovery: "" }),
    [],
  );
  const addTarget = useCallback(() => {
    const { selectedService, selectedState, selectedRecovery } = form;
    if (!selectedService || !selectedState || !selectedRecovery) return;
    setTargets((current) => [
      ...current,
      {
        unit: selectedService.name,
        desired_state: selectedState,
        expected_enablement: selectedService.enabled_state ?? "",
        recover: selectedRecovery === "enabled",
      },
    ]);
    resetForm();
    setSaved(false);
  }, [form, resetForm, setSaved, setTargets]);
  const updateTarget = useCallback(
    (unit: string, update: Partial<WatchdogTarget>) => {
      setTargets((current) =>
        current.map((target) => (target.unit === unit ? { ...target, ...update } : target)),
      );
      setSaved(false);
    },
    [setSaved, setTargets],
  );
  const removeTarget = useCallback(
    (unit: string) => {
      setTargets((current) => current.filter((target) => target.unit !== unit));
      setSaved(false);
    },
    [setSaved, setTargets],
  );
  return { form, setForm, addTarget, updateTarget, removeTarget };
};

/**
 * Exposes page data, filtered inventory, and user actions to the page widgets.
 */
export const useServiceMonitoring = (enabled: boolean) => {
  const api = useApi();
  const { getLabel } = useLanguage();
  const configuration = useWatchdogConfiguration(api, getLabel, enabled);
  const setTargets = useCallback<TargetsUpdater>(
    (update) =>
      configuration.setData((current) => ({ ...current, targets: update(current.targets) })),
    [configuration.setData],
  );
  const setSaved = useCallback<SavedSetter>(
    (saved) => configuration.setData((current) => ({ ...current, saved })),
    [configuration.setData],
  );
  const draft = useWatchdogDraft(setTargets, setSaved);
  const monitoredUnits = useMemo(
    () => new Set(configuration.targets.map((target) => target.unit)),
    [configuration.targets],
  );
  const availableServices = useMemo(
    () => configuration.inventory.filter((service) => !monitoredUnits.has(service.name)),
    [configuration.inventory, monitoredUnits],
  );
  return {
    ...configuration,
    ...draft,
    availableServices,
    hasChanges:
      JSON.stringify(configuration.targets) !== JSON.stringify(configuration.savedTargets),
  };
};
