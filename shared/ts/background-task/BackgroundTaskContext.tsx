import type { Dispatch, PropsWithChildren, ReactElement, SetStateAction } from "react";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

/** Stable, service-owned loader and poller for one application task shape. */
export interface BackgroundTaskAdapter<Task> {
  /** Loads the most recent task for the provider's current task key. */
  loadLatest: (taskKey: string) => Promise<Task | null>;
  /** Reads one task by its service-owned identifier. */
  poll: (taskId: string) => Promise<Task>;
  /** Lists all queued and running tasks owned by the service, when supported. */
  loadActiveTasks?: (taskKey: string) => Promise<Task[]>;
  /** Extracts the identifier used by `poll`. */
  getId: (task: Task) => string;
  /** Reports whether the task should continue polling. */
  isActive: (task: Task) => boolean;
}

/** State and lifecycle actions shared by background-task controls. */
export interface BackgroundTaskContextValue<Task> {
  /** Identity of the current service-owned task scope. */
  taskKey: string;
  /** Most recently loaded or action-returned task. */
  task: Task | null;
  /** Latest queued and running task snapshots reported by the service. */
  activeTasks: Task[];
  /** True until the first active-task list request completes. */
  activeTasksLoading: boolean;
  /** True when the latest active-task list request failed. */
  activeTasksError: boolean;
  /** True while the provider loads the most recent task. */
  loading: boolean;
  /** True while a caller-supplied task action runs. */
  busy: boolean;
  /** Localized message for the most recent load, poll, or action failure. */
  error: string | null;
  /** Runs a service action and stores the returned task or localized failure. */
  execute: (action: () => Promise<Task | null>, failureMessage: string) => Promise<void>;
  /** Clears the currently displayed action or polling error. */
  clearError: () => void;
}

/** Props for the service-agnostic polling provider. */
export interface BackgroundTaskProviderProps<Task> extends PropsWithChildren {
  /** Stable identity of the task being monitored, such as gallery ID plus task kind. */
  taskKey: string;
  /** Adapter mapping the owning service's API and task type. */
  adapter: BackgroundTaskAdapter<Task>;
  /** Enables latest-task loading, normally when the containing view is open. */
  enabled?: boolean;
  /** Poll interval in milliseconds. */
  pollIntervalMs?: number;
  /** Localized message used when loading the latest task fails. */
  loadFailedMessage: string;
  /** Localized message used when refreshing an active task fails. */
  refreshFailedMessage: string;
}

/** Internal React context carrying state for the nearest task scope. */
const BackgroundTaskContext = createContext<BackgroundTaskContextValue<unknown> | null>(null);

/** Owns task loading, polling, action state, and errors for its child controls. */
// biome-ignore lint/complexity/noExcessiveLinesPerFunction: The provider coordinates one task scope and its React lifecycle.
export function BackgroundTaskProvider<Task>({
  taskKey,
  adapter,
  enabled = true,
  pollIntervalMs = 3000,
  loadFailedMessage,
  refreshFailedMessage,
  children,
}: BackgroundTaskProviderProps<Task>): ReactElement {
  const [task, setTask] = useState<Task | null>(null);
  const [activeTasks, setActiveTasks] = useState<Task[]>([]);
  const [activeTasksLoading, setActiveTasksLoading] = useState(Boolean(adapter.loadActiveTasks));
  const [activeTasksError, setActiveTasksError] = useState(false);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const actionRunning = useRef(false);

  useEffect(() => {
    if (!enabled) return;
    let mounted = true;
    setLoading(true);
    setError(null);
    void adapter
      .loadLatest(taskKey)
      .then((latest) => {
        if (mounted) setTask(latest);
      })
      .catch(() => {
        if (mounted) setError(loadFailedMessage);
      })
      .finally(() => {
        if (mounted) setLoading(false);
      });
    return () => {
      mounted = false;
    };
  }, [taskKey, enabled, adapter, loadFailedMessage]);

  useEffect(
    () =>
      startActiveTaskPolling({
        adapter,
        taskKey,
        enabled,
        pollIntervalMs,
        setTasks: setActiveTasks,
        setLoading: setActiveTasksLoading,
        setLoadError: setActiveTasksError,
        setTask,
      }),
    [taskKey, enabled, adapter, pollIntervalMs],
  );

  useEffect(() => {
    if (!task || !adapter.isActive(task)) return;
    let active = true;
    let timer: number;
    // biome-ignore lint/complexity/noExcessiveCognitiveComplexity: Keep one poll attempt and its retry scheduling together.
    const refresh = async (): Promise<void> => {
      try {
        const current = await adapter.poll(adapter.getId(task));
        if (active) {
          setTask(current);
          setError(null);
        }
      } catch {
        if (active) setError(refreshFailedMessage);
      } finally {
        if (active) timer = window.setTimeout(() => void refresh(), pollIntervalMs);
      }
    };
    timer = window.setTimeout(() => void refresh(), pollIntervalMs);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [task, adapter, pollIntervalMs, refreshFailedMessage]);

  const execute = useCallback(
    async (action: () => Promise<Task | null>, failureMessage: string): Promise<void> => {
      if (actionRunning.current) return;
      actionRunning.current = true;
      setBusy(true);
      setError(null);
      try {
        storeActionTask(await action(), adapter, setTask, setActiveTasks);
      } catch {
        setError(failureMessage);
      } finally {
        actionRunning.current = false;
        setBusy(false);
      }
    },
    [adapter],
  );
  const clearError = useCallback(() => setError(null), []);
  const value = useMemo(
    () => ({
      taskKey,
      task,
      activeTasks,
      activeTasksLoading,
      activeTasksError,
      loading,
      busy,
      error,
      execute,
      clearError,
    }),
    [
      taskKey,
      task,
      activeTasks,
      activeTasksLoading,
      activeTasksError,
      loading,
      busy,
      error,
      execute,
      clearError,
    ],
  );

  return (
    <BackgroundTaskContext.Provider value={value as BackgroundTaskContextValue<unknown>}>
      {children}
    </BackgroundTaskContext.Provider>
  );
}

/** Options for polling a service's active task queue. */
interface ActiveTaskPollingOptions<Task> {
  /** Service adapter supplying active snapshots and task identity rules. */
  adapter: BackgroundTaskAdapter<Task>;
  /** Stable service scope used for the active-task request. */
  taskKey: string;
  /** Whether the provider should poll for active work. */
  enabled: boolean;
  /** Delay between queue refresh requests. */
  pollIntervalMs: number;
  /** Stores the latest active-task snapshots. */
  setTasks: Dispatch<SetStateAction<Task[]>>;
  /** Stores whether the initial queue request is pending. */
  setLoading: Dispatch<SetStateAction<boolean>>;
  /** Stores whether the latest queue request failed. */
  setLoadError: Dispatch<SetStateAction<boolean>>;
  /** Attaches the provider to newly discovered active work. */
  setTask: Dispatch<SetStateAction<Task | null>>;
}

/** Polls the service queue without overlapping requests and stops on unmount. */
function startActiveTaskPolling<Task>({
  adapter,
  taskKey,
  enabled,
  pollIntervalMs,
  setTasks,
  setLoading,
  setLoadError,
  setTask,
}: ActiveTaskPollingOptions<Task>): () => void {
  const loadActiveTasks = adapter.loadActiveTasks;
  if (!enabled || !loadActiveTasks) {
    setTasks([]);
    setLoading(false);
    setLoadError(false);
    return () => {};
  }
  let mounted = true;
  let timer: number;
  const refresh = async (): Promise<void> => {
    const result = await fetchActiveTasks(loadActiveTasks, taskKey);
    if (!mounted) return;
    applyActiveTaskList({
      result,
      adapter,
      setTasks,
      setLoadError,
      setTask,
    });
    setLoading(false);
    timer = window.setTimeout(() => void refresh(), pollIntervalMs);
  };
  setLoading(true);
  setLoadError(false);
  void refresh();
  return () => {
    mounted = false;
    window.clearTimeout(timer);
  };
}

/** Fetches the latest queue and converts errors into explicit UI state. */
async function fetchActiveTasks<Task>(
  load: (taskKey: string) => Promise<Task[]>,
  taskKey: string,
): Promise<{ tasks: Task[]; failed: boolean }> {
  try {
    return { tasks: await load(taskKey), failed: false };
  } catch {
    return { tasks: [], failed: true };
  }
}

/** State updates required to apply one active-task polling response. */
interface ActiveTaskListUpdate<Task> {
  /** Active snapshots or an explicit retrieval failure. */
  result: { tasks: Task[]; failed: boolean };
  /** Service-specific task identity and active-state behavior. */
  adapter: BackgroundTaskAdapter<Task>;
  /** Stores the refreshed active queue. */
  setTasks: Dispatch<SetStateAction<Task[]>>;
  /** Stores whether the queue request failed. */
  setLoadError: Dispatch<SetStateAction<boolean>>;
  /** Attaches to the first active task when current task is terminal. */
  setTask: Dispatch<SetStateAction<Task | null>>;
}

/** Applies a successful active-task response or exposes its failure state. */
function applyActiveTaskList<Task>({
  result,
  adapter,
  setTasks,
  setLoadError,
  setTask,
}: ActiveTaskListUpdate<Task>): void {
  if (result.failed) {
    setLoadError(true);
    return;
  }
  setTasks(result.tasks);
  setTask((current) => discoverActiveTask(current, result.tasks, adapter.isActive));
  setLoadError(false);
}

/** Saves an action result and adds active work to the provider's queue snapshot. */
function storeActionTask<Task>(
  task: Task | null,
  adapter: BackgroundTaskAdapter<Task>,
  setTask: Dispatch<SetStateAction<Task | null>>,
  setActiveTasks: Dispatch<SetStateAction<Task[]>>,
): void {
  setTask(task);
  if (!task || !adapter.isActive(task)) return;
  setActiveTasks((current) => upsertActiveTask(current, task, adapter.getId));
}

/** Attaches to newly discovered active work unless the current task is already active. */
function discoverActiveTask<Task>(
  current: Task | null,
  activeTasks: Task[],
  isActive: (task: Task) => boolean,
): Task | null {
  if (current && isActive(current)) return current;
  return activeTasks[0] ?? current;
}

/** Replaces a task snapshot by ID or adds it to the active queue. */
function upsertActiveTask<Task>(
  tasks: Task[],
  nextTask: Task,
  getId: (task: Task) => string,
): Task[] {
  const id = getId(nextTask);
  const existingIndex = tasks.findIndex((task) => getId(task) === id);
  if (existingIndex < 0) return [...tasks, nextTask];
  return tasks.map((task, index) => (index === existingIndex ? nextTask : task));
}

/** Reads the nearest task provider using the caller's service-owned task type. */
export function useBackgroundTask<Task>(): BackgroundTaskContextValue<Task> {
  const value = useContext(BackgroundTaskContext);
  if (!value) throw new Error("useBackgroundTask must be used inside BackgroundTaskProvider.");
  return value as BackgroundTaskContextValue<Task>;
}
