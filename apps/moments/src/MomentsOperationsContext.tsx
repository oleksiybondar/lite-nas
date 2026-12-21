import type { Dispatch, PropsWithChildren, ReactElement, SetStateAction } from "react";
import { createContext, useCallback, useContext, useEffect, useState } from "react";
import {
  clearMomentsQueue,
  loadAIModels,
  loadMomentsQueue,
  reloadAIModel,
  restartAIModel,
  unloadAIModel,
  upgradeAIModel,
} from "./api";
import type { AIModelStatus, MomentsQueue } from "./schemas";

interface MomentsOperationsValue {
  models: AIModelStatus[];
  queue: MomentsQueue;
  modelsLoadingFailed: boolean;
  queueLoadingFailed: boolean;
  actionFailed: boolean;
  reloading: string | null;
  upgrading: string | null;
  upgradeFailed: boolean;
  unloading: string | null;
  unloadFailed: boolean;
  restarting: string | null;
  restartFailed: boolean;
  cleared: number | null;
  refresh: () => Promise<void>;
  reload: (id: "caption" | "embedding") => Promise<void>;
  upgrade: () => Promise<void>;
  unload: (id: AIModelStatus["id"]) => Promise<void>;
  restart: (id: AIModelStatus["id"]) => Promise<void>;
  clearQueue: () => Promise<void>;
}

/** Owns progress and failure feedback for explicit AI worker service restarts. */
function useModelRestart(refresh: () => Promise<void>) {
  const [restarting, setRestarting] = useState<string | null>(null);
  const [restartFailed, setRestartFailed] = useState(false);
  const restart = useCallback(
    async (id: AIModelStatus["id"]): Promise<void> => {
      setRestarting(id);
      setRestartFailed(false);
      try {
        await restartAIModel(id);
        await refresh();
      } catch {
        setRestartFailed(true);
      } finally {
        setRestarting(null);
      }
    },
    [refresh],
  );
  return { restarting, restartFailed, restart };
}

const emptyQueue: MomentsQueue = { items: [] };
const MomentsOperationsContext = createContext<MomentsOperationsValue | null>(null);

/** Loads model or queue data and records failures on the matching page state. */
async function refreshOperations(options: {
  section: "models" | "queue";
  setModels: (models: AIModelStatus[]) => void;
  setQueue: (queue: MomentsQueue) => void;
  setModelsLoadingFailed: (failed: boolean) => void;
  setQueueLoadingFailed: (failed: boolean) => void;
}): Promise<void> {
  const { section, setModels, setQueue, setModelsLoadingFailed, setQueueLoadingFailed } = options;
  if (section === "models") {
    try {
      setModels(await loadAIModels());
      setModelsLoadingFailed(false);
    } catch {
      setModelsLoadingFailed(true);
    }
    return;
  }
  try {
    setQueue(await loadMomentsQueue());
    setQueueLoadingFailed(false);
  } catch {
    setQueue(emptyQueue);
    setQueueLoadingFailed(true);
  }
}

/** Creates model reload and queue clear actions with shared feedback behavior. */
function useOperationsActions(actions: {
  refresh: () => Promise<void>;
  setModels: Dispatch<SetStateAction<AIModelStatus[]>>;
  setActionFailed: Dispatch<SetStateAction<boolean>>;
  setReloading: Dispatch<SetStateAction<string | null>>;
  setUpgrading: Dispatch<SetStateAction<string | null>>;
  setUpgradeFailed: Dispatch<SetStateAction<boolean>>;
  setCleared: Dispatch<SetStateAction<number | null>>;
}): Pick<
  MomentsOperationsValue,
  | "reload"
  | "upgrade"
  | "clearQueue"
  | "unload"
  | "unloading"
  | "unloadFailed"
  | "restart"
  | "restarting"
  | "restartFailed"
> {
  const {
    refresh,
    setModels,
    setActionFailed,
    setReloading,
    setUpgrading,
    setUpgradeFailed,
    setCleared,
  } = actions;
  const reload = useCallback(
    async (id: "caption" | "embedding"): Promise<void> => {
      setReloading(id);
      setActionFailed(false);
      try {
        const updated = await reloadAIModel(id);
        setModels((current) => current.map((model) => (model.id === updated.id ? updated : model)));
      } catch {
        setActionFailed(true);
        await refresh();
      } finally {
        setReloading(null);
      }
    },
    [refresh, setModels, setActionFailed, setReloading],
  );
  const upgrade = useCallback(async (): Promise<void> => {
    setUpgrading("embedding");
    setUpgradeFailed(false);
    try {
      const updated = await upgradeAIModel("embedding");
      setModels((current) => current.map((model) => (model.id === updated.id ? updated : model)));
    } catch {
      setUpgradeFailed(true);
      await refresh();
    } finally {
      setUpgrading(null);
    }
  }, [refresh, setModels, setUpgradeFailed, setUpgrading]);
  const clearQueue = useCallback(async (): Promise<void> => {
    setActionFailed(false);
    setCleared(null);
    try {
      setCleared(await clearMomentsQueue());
      await refresh();
    } catch {
      setActionFailed(true);
    }
  }, [refresh, setActionFailed, setCleared]);
  const modelUnload = useModelUnload(refresh);
  const modelRestart = useModelRestart(refresh);
  return { reload, upgrade, clearQueue, ...modelUnload, ...modelRestart };
}

/** Owns explicit offload progress and feedback independently of reload and upgrade actions. */
function useModelUnload(refresh: () => Promise<void>) {
  const [unloading, setUnloading] = useState<string | null>(null);
  const [unloadFailed, setUnloadFailed] = useState(false);
  const unload = useCallback(
    async (id: AIModelStatus["id"]): Promise<void> => {
      setUnloading(id);
      setUnloadFailed(false);
      try {
        await unloadAIModel(id);
        await refresh();
      } catch {
        setUnloadFailed(true);
      } finally {
        setUnloading(null);
      }
    },
    [refresh],
  );
  return { unloading, unloadFailed, unload };
}

/** Refreshes the selected operations panel immediately and on a fixed cadence. */
function useOperationsRefresh(enabled: boolean, refresh: () => Promise<void>): void {
  useEffect(() => {
    if (!enabled) return;
    void refresh();
    const interval = window.setInterval(() => void refresh(), 30_000);
    return () => window.clearInterval(interval);
  }, [enabled, refresh]);
}

/** Owns authenticated model and queue requests, refresh cadence, and action feedback. */
export function MomentsOperationsProvider({
  children,
  enabled,
  section,
}: PropsWithChildren<{ enabled: boolean; section: "models" | "queue" }>): ReactElement {
  const [models, setModels] = useState<AIModelStatus[]>([]);
  const [queue, setQueue] = useState<MomentsQueue>(emptyQueue);
  const [modelsLoadingFailed, setModelsLoadingFailed] = useState(false);
  const [queueLoadingFailed, setQueueLoadingFailed] = useState(false);
  const [actionFailed, setActionFailed] = useState(false);
  const [reloading, setReloading] = useState<string | null>(null);
  const [upgrading, setUpgrading] = useState<string | null>(null);
  const [upgradeFailed, setUpgradeFailed] = useState(false);
  const [cleared, setCleared] = useState<number | null>(null);

  const refresh = useCallback(async (): Promise<void> => {
    await refreshOperations({
      section,
      setModels,
      setQueue,
      setModelsLoadingFailed,
      setQueueLoadingFailed,
    });
  }, [section]);
  const actions = useOperationsActions({
    refresh,
    setModels,
    setActionFailed,
    setReloading,
    setUpgrading,
    setUpgradeFailed,
    setCleared,
  });

  useOperationsRefresh(enabled, refresh);

  const value: MomentsOperationsValue = {
    models,
    queue,
    modelsLoadingFailed,
    queueLoadingFailed,
    actionFailed,
    reloading,
    upgrading,
    upgradeFailed,
    cleared,
    refresh,
    ...actions,
  };
  return (
    <MomentsOperationsContext.Provider value={value}>{children}</MomentsOperationsContext.Provider>
  );
}

/** Reads the authenticated Moments operations state supplied by the shell. */
export function useMomentsOperations(): MomentsOperationsValue {
  const value = useContext(MomentsOperationsContext);
  if (!value)
    throw new Error("useMomentsOperations must be used inside MomentsOperationsProvider.");
  return value;
}
