import type { Dispatch, PropsWithChildren, ReactElement, SetStateAction } from "react";
import { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { clearMomentsQueue, loadAIModels, loadMomentsQueue, reloadAIModel } from "./api";
import type { AIModelStatus, MomentsQueue } from "./schemas";

interface MomentsOperationsValue {
  models: AIModelStatus[];
  queue: MomentsQueue;
  modelsLoadingFailed: boolean;
  queueLoadingFailed: boolean;
  actionFailed: boolean;
  reloading: string | null;
  cleared: number | null;
  refresh: () => Promise<void>;
  reload: (id: "blip" | "embedding") => Promise<void>;
  clearQueue: () => Promise<void>;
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
    setQueueLoadingFailed(true);
  }
}

/** Creates model reload and queue clear actions with shared feedback behavior. */
function useOperationsActions(actions: {
  refresh: () => Promise<void>;
  setModels: Dispatch<SetStateAction<AIModelStatus[]>>;
  setActionFailed: Dispatch<SetStateAction<boolean>>;
  setReloading: Dispatch<SetStateAction<string | null>>;
  setCleared: Dispatch<SetStateAction<number | null>>;
}): Pick<MomentsOperationsValue, "reload" | "clearQueue"> {
  const { refresh, setModels, setActionFailed, setReloading, setCleared } = actions;
  const reload = useCallback(
    async (id: "blip" | "embedding"): Promise<void> => {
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
  return { reload, clearQueue };
}

/** Memoizes the provider snapshot so consumers update only when an exposed value changes. */
function useOperationsValue(
  state: Omit<MomentsOperationsValue, "refresh" | "reload" | "clearQueue">,
  actions: Pick<MomentsOperationsValue, "refresh" | "reload" | "clearQueue">,
): MomentsOperationsValue {
  const {
    models,
    queue,
    modelsLoadingFailed,
    queueLoadingFailed,
    actionFailed,
    reloading,
    cleared,
  } = state;
  const { refresh, reload, clearQueue } = actions;
  return useMemo(
    () => ({
      models,
      queue,
      modelsLoadingFailed,
      queueLoadingFailed,
      actionFailed,
      reloading,
      cleared,
      refresh,
      reload,
      clearQueue,
    }),
    [
      models,
      queue,
      modelsLoadingFailed,
      queueLoadingFailed,
      actionFailed,
      reloading,
      cleared,
      refresh,
      reload,
      clearQueue,
    ],
  );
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
    setCleared,
  });

  useEffect(() => {
    if (!enabled) return;
    void refresh();
    const interval = window.setInterval(() => void refresh(), 30_000);
    return () => window.clearInterval(interval);
  }, [enabled, refresh]);

  const value = useOperationsValue(
    { models, queue, modelsLoadingFailed, queueLoadingFailed, actionFailed, reloading, cleared },
    { refresh, ...actions },
  );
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
