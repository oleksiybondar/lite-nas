import {
  BackgroundTaskActions,
  type BackgroundTaskAdapter,
  BackgroundTaskProgress,
  BackgroundTaskProvider,
  useBackgroundTask,
} from "@lite-nas/background-task";
import { FolderSelectionDialog, hostPathSchema } from "@lite-nas/file-browser";
import { useLanguage } from "@lite-nas/language";
import { Alert, Button, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";
import { useEffect, useMemo, useState } from "react";
import { z } from "zod";
import { del, get, post, type SecurityDelete, type SecurityGet, type SecurityPost } from "./api";

const taskSchema = z.object({
  task_id: z.string().regex(/^[a-f0-9]{32}$/),
  kind: z.string().optional(),
  state: z.enum(["queued", "running", "succeeded", "failed", "cancelled"]),
  output: z.string(),
  error: z.string().optional(),
  progress: z
    .object({ percent: z.number().min(0).max(100).optional(), message: z.string().optional() })
    .optional(),
});
type Task = z.infer<typeof taskSchema>;
const antivirusInfoSchema = z.object({
  state: z.enum(["ready", "missing_signatures"]),
  update_state: z.enum(["idle", "queued", "updating", "failed"]),
  update_details: z.string().optional(),
  engine_version: z.string().optional(),
  signature_updated_at: z.string().optional(),
  signature_database_count: z.number(),
  details: z.string().optional(),
});
const integrityInfoSchema = z.object({
  baseline_available: z.boolean(),
  baseline_path: z.string(),
  baseline_updated_at: z.string().optional(),
  baseline_size: z.number().optional(),
  details: z.string().optional(),
});
type TaskKind = "integrity" | "antivirus" | "baseline";
type ServiceTaskKind = Exclude<TaskKind, "baseline">;
type ServiceActivity = "checking" | "idle" | "busy" | "unavailable";

/** Maps a task kind to the localized page title. */
const pageLabel = (kind: TaskKind): string => {
  if (kind === "antivirus") return "navigation.Antivirus";
  if (kind === "baseline") return "admin.securityTasks.baselineTitle";
  return "navigation.Integrity";
};

/** Selects the task creation endpoint for one supported security task. */
const endpointForKind = (kind: TaskKind): string => {
  if (kind === "antivirus") return "antivirus/scans";
  if (kind === "baseline") return "integrity/baselines";
  return "integrity/checks";
};

/** Selects which service owns a task snapshot. */
const serviceForKind = (kind: TaskKind): "antivirus" | "integrity" =>
  kind === "antivirus" ? "antivirus" : "integrity";

/** Renders security task controls sharing one active-task state per service. */
export function TaskPage({ kind }: { kind: ServiceTaskKind }): ReactElement {
  const { getLabel } = useLanguage();
  const [serviceActivity, setServiceActivity] = useState<ServiceActivity>("checking");
  const adapter = useMemo(() => createTaskAdapter(kind), [kind]);
  useEffect(() => watchServiceActivity(kind, setServiceActivity), [kind]);
  return (
    <BackgroundTaskProvider
      taskKey={kind}
      adapter={adapter}
      loadFailedMessage={getLabel("admin.securityTasks.loadFailed")}
      refreshFailedMessage={getLabel("admin.securityTasks.refreshFailed")}
    >
      {kind === "integrity" ? (
        <>
          <TaskControls
            kind="integrity"
            taskKey={kind}
            showInfo
            get={get}
            post={post}
            del={del}
            serviceActivity={serviceActivity}
          />
          <TaskControls
            kind="baseline"
            taskKey={kind}
            get={get}
            post={post}
            del={del}
            serviceActivity={serviceActivity}
          />
        </>
      ) : (
        <TaskControls
          kind="antivirus"
          taskKey={kind}
          showInfo
          get={get}
          post={post}
          del={del}
          serviceActivity={serviceActivity}
        />
      )}
    </BackgroundTaskProvider>
  );
}

/** Owns the localized start action and folder selection for one scan page. */
// biome-ignore lint/complexity/noExcessiveCognitiveComplexity: The task flow keeps request status, validation, and feedback together.
// biome-ignore lint/complexity/noExcessiveLinesPerFunction: The task flow keeps request status, validation, and feedback together.
function TaskControls({
  kind,
  taskKey,
  showInfo = false,
  get,
  post,
  del,
  serviceActivity,
}: {
  kind: TaskKind;
  taskKey: ServiceTaskKind;
  showInfo?: boolean;
  get: SecurityGet;
  post: SecurityPost;
  del: SecurityDelete;
  serviceActivity: "checking" | "idle" | "busy" | "unavailable";
}): ReactElement {
  const { getLabel } = useLanguage();
  const { task, loading, error, execute, busy } = useBackgroundTask<Task>();
  const [pickerOpen, setPickerOpen] = useState(false);
  const [startDetail, setStartDetail] = useState<string | null>(null);
  const [info, setInfo] = useState<
    z.infer<typeof antivirusInfoSchema> | z.infer<typeof integrityInfoSchema> | null
  >(null);
  const [infoError, setInfoError] = useState(false);
  const [updateError, setUpdateError] = useState<string | null>(null);
  const active = task?.state === "queued" || task?.state === "running";
  const label = getLabel(pageLabel(kind));
  const expectedTaskKind = taskKindFor(kind);
  const displayedTask = task && (!task.kind || task.kind === expectedTaskKind) ? task : null;
  useEffect(() => {
    if (!showInfo) return;
    let mounted = true;
    const service = kind === "antivirus" ? "antivirus" : "integrity";
    void get(`/api/security/tasks/${service}/info`)
      .execute()
      // biome-ignore lint/complexity/noExcessiveCognitiveComplexity: The task flow keeps request status, validation, and feedback together.
      .then(async (response) => {
        if (!response.ok) throw new Error("info read failed");
        const envelope = await response.json();
        const data = z
          .object({ data: kind === "antivirus" ? antivirusInfoSchema : integrityInfoSchema })
          .parse(envelope).data;
        if (mounted) {
          setInfo(data);
          setInfoError(false);
        }
      })
      .catch(() => {
        if (mounted) {
          setInfo(null);
          setInfoError(true);
        }
      });
    return () => {
      mounted = false;
    };
  }, [get, kind, showInfo]);
  useEffect(() => {
    if (
      !showInfo ||
      kind !== "antivirus" ||
      !info ||
      !("update_state" in info) ||
      !["queued", "updating"].includes(info.update_state)
    )
      return;
    const timer = window.setInterval(() => {
      void get("/api/security/tasks/antivirus/info")
        .execute()
        .then(async (response) => {
          if (!response.ok) throw new Error("signature status read failed");
          const envelope = z.object({ data: antivirusInfoSchema }).parse(await response.json());
          setInfo(envelope.data);
        })
        .catch(() => setInfoError(true));
    }, 3000);
    return () => window.clearInterval(timer);
  }, [get, info, kind, showInfo]);
  const updateSignatures = (): void => {
    setUpdateError(null);
    void post("/api/security/tasks/antivirus/signatures/update")
      .execute()
      .then(async (response) => {
        if (!response.ok) throw new Error(await readResponseError(response));
        const envelope = z
          .object({ data: z.object({ state: z.enum(["queued", "updating", "already_updating"]) }) })
          .parse(await response.json());
        // biome-ignore lint/complexity/noExcessiveCognitiveComplexity: The task flow keeps request status, validation, and feedback together.
        setInfo((current) =>
          current && "update_state" in current
            ? {
                ...current,
                update_state:
                  envelope.data.state === "already_updating" ? "updating" : envelope.data.state,
              }
            : current,
        );
      })
      .catch((error: unknown) =>
        setUpdateError(
          error instanceof Error ? error.message : getLabel("admin.securityTasks.updateFailed"),
        ),
      );
  };
  const start = (folder?: string): void => {
    setStartDetail(null);
    // biome-ignore lint/complexity/noExcessiveCognitiveComplexity: The task flow keeps request status, validation, and feedback together.
    void execute(async () => {
      try {
        return await startTask(post, kind, taskKey, folder);
      } catch (error) {
        setStartDetail(error instanceof Error ? error.message : null);
        throw error;
      }
    }, getLabel("admin.securityTasks.startFailed"));
  };
  const clear = (): void => {
    if (!displayedTask || serviceActivity !== "idle") return;
    void execute(
      async () => clearTask(del, kind, taskKey, displayedTask),
      getLabel("admin.securityTasks.clearFailed"),
    );
  };
  let statusAlert: ReactElement | null = null;
  if (showInfo && info && kind === "antivirus" && "state" in info) {
    statusAlert = (
      <Alert severity={info.state === "ready" ? "success" : "warning"}>
        {getLabel(
          info.state === "ready"
            ? "admin.securityTasks.signaturesReady"
            : "admin.securityTasks.signaturesMissing",
        )}
        {info.signature_updated_at
          ? ` · ${new Date(info.signature_updated_at).toLocaleString()}`
          : ""}
      </Alert>
    );
  } else if (showInfo && info && "baseline_available" in info) {
    statusAlert = (
      <Alert severity={info.baseline_available ? "success" : "warning"}>
        {getLabel(
          info.baseline_available
            ? "admin.securityTasks.baselineReady"
            : "admin.securityTasks.baselineMissing",
        )}
        {info.baseline_updated_at
          ? ` · ${new Date(info.baseline_updated_at).toLocaleString()}`
          : ""}
      </Alert>
    );
  }
  return (
    <Stack spacing={2} data-testid={`${kind}-page`}>
      {kind === "baseline" && <Typography variant="h2">{label}</Typography>}
      {statusAlert}
      {showInfo && infoError && (
        <Alert severity="error">{getLabel("admin.securityTasks.infoFailed")}</Alert>
      )}
      {showInfo && info && "details" in info && info.details && (
        <Alert severity="warning">{info.details}</Alert>
      )}
      {showInfo && kind === "antivirus" && info && "update_state" in info && (
        <Stack spacing={1}>
          <Button
            variant="outlined"
            onClick={updateSignatures}
            disabled={info.update_state === "queued" || info.update_state === "updating"}
          >
            {info.update_state === "queued" || info.update_state === "updating"
              ? getLabel("admin.securityTasks.updatingSignatures")
              : getLabel("admin.securityTasks.updateSignatures")}
          </Button>
          {info.update_details && (
            <Typography role={info.update_state === "failed" ? "alert" : undefined}>
              {info.update_details}
            </Typography>
          )}
          {updateError && <Alert severity="error">{updateError}</Alert>}
        </Stack>
      )}
      <BackgroundTaskActions
        startLabel={getLabel(
          kind === "baseline"
            ? "admin.securityTasks.generateBaseline"
            : "admin.securityTasks.start",
        )}
        active={Boolean(active && kind !== "antivirus")}
        disabled={loading}
        onStart={() => (kind === "antivirus" ? setPickerOpen(true) : start())}
      />
      {kind === "antivirus" && (
        <FolderSelectionDialog
          open={pickerOpen}
          onClose={() => setPickerOpen(false)}
          initialDirectory="/home"
          onSelect={(folder) => {
            setPickerOpen(false);
            start(folder);
          }}
        />
      )}
      {error && <Alert severity="error">{error}</Alert>}
      {error && startDetail && <Alert severity="error">{startDetail}</Alert>}
      {displayedTask && !active && serviceActivity === "unavailable" && (
        <Alert severity="warning">{getLabel("admin.securityTasks.idleCheckFailed")}</Alert>
      )}
      {displayedTask && (
        <Stack spacing={1}>
          <BackgroundTaskProgress
            active={displayedTask.state === "queued" || displayedTask.state === "running"}
            label={getLabel("admin.securityTasks.progress")}
            value={displayedTask.progress?.percent ?? null}
          >
            <Typography>{getLabel(`admin.securityTasks.state.${displayedTask.state}`)}</Typography>
            {displayedTask.progress?.message && (
              <Typography>{displayedTask.progress.message}</Typography>
            )}
            {displayedTask.error && <Typography role="alert">{displayedTask.error}</Typography>}
            {displayedTask.output && <pre>{displayedTask.output}</pre>}
          </BackgroundTaskProgress>
          {!active && (
            <Button
              variant="outlined"
              onClick={clear}
              disabled={busy || loading || serviceActivity !== "idle"}
            >
              {getLabel("admin.securityTasks.clearResult")}
            </Button>
          )}
        </Stack>
      )}
    </Stack>
  );
}

/** Starts a scan and validates the returned task snapshot before displaying it. */
async function startTask(
  post: SecurityPost,
  kind: TaskKind,
  taskKey: ServiceTaskKind,
  folder?: string,
): Promise<Task> {
  const endpoint = endpointForKind(kind);
  const payload = kind === "antivirus" ? { folder: hostPathSchema.parse(folder) } : undefined;
  const response = await post(`/api/security/tasks/${endpoint}`, payload).execute();
  if (!response.ok) throw new Error(await readResponseError(response));
  const envelope = z
    .object({
      success: z.literal(true),
      data: z.object({
        task_id: z.string().regex(/^[a-f0-9]{32}$/),
        state: z.enum(["queued", "running", "succeeded", "failed", "cancelled"]),
      }),
    })
    .parse(await response.json());
  window.sessionStorage.setItem(`security-task:${taskKey}`, envelope.data.task_id);
  return {
    task_id: envelope.data.task_id,
    kind: taskKindFor(kind),
    state: envelope.data.state,
    output: "",
  };
}

/** Clears one displayed terminal task after the owning service confirms it is idle. */
async function clearTask(
  deleteRequest: SecurityDelete,
  kind: TaskKind,
  taskKey: ServiceTaskKind,
  task: Task,
): Promise<null> {
  const service = serviceForKind(kind);
  const response = await deleteRequest(
    `/api/security/tasks/${service}/tasks/${encodeURIComponent(task.task_id)}`,
  ).execute();
  if (!response.ok) throw new Error(await readResponseError(response));
  z.object({
    success: z.literal(true),
    data: z.object({ state: z.literal("cleared") }),
  }).parse(await response.json());
  const savedKeys = taskKey === "integrity" ? ["integrity", "baseline"] : [taskKey];
  for (const savedKey of savedKeys) {
    if (window.sessionStorage.getItem(`security-task:${savedKey}`) === task.task_id) {
      window.sessionStorage.removeItem(`security-task:${savedKey}`);
    }
  }
  return null;
}

/** Extracts a safe, server-provided detail from an unsuccessful API response. */
async function readResponseError(response: Response): Promise<string> {
  try {
    const body = z
      .object({ detail: z.string().optional(), message: z.string().optional() })
      .passthrough()
      .parse(await response.json());
    return body.detail ?? body.message ?? `Request failed with status ${response.status}.`;
  } catch {
    return `Request failed with status ${response.status}.`;
  }
}

/** Reads and validates one task snapshot through the authenticated API client. */
async function readTask(get: SecurityGet, path: string): Promise<Task> {
  const response = await get(path).execute();
  if (!response.ok) throw new Error("task read failed");
  const envelope = z.object({ data: taskSchema }).parse(await response.json());
  return envelope.data;
}

/** Reads the service's current queued and running task snapshots. */
async function readActiveTasks(
  get: SecurityGet,
  service: "antivirus" | "integrity",
): Promise<Task[]> {
  const response = await get(`/api/security/tasks/${service}/active-tasks`).execute();
  if (!response.ok) throw new Error("active task read failed");
  const envelope = z
    .object({ data: z.object({ tasks: z.array(taskSchema).max(64) }) })
    .parse(await response.json());
  return envelope.data.tasks;
}

/** Selects the running task first, then the oldest queued task. */
function selectActiveTask(tasks: Task[]): Task | null {
  return tasks.find((task) => task.state === "running") ?? tasks[0] ?? null;
}

/** Builds the stable API adapter used by one service's task provider. */
function createTaskAdapter(kind: ServiceTaskKind): BackgroundTaskAdapter<Task> {
  return {
    loadLatest: loadLatestTask,
    poll: (id) => pollTask(id, kind),
    getId: (task) => task.task_id,
    isActive: (task) => task.state === "queued" || task.state === "running",
  };
}

/** Restores an active task or the latest task ID saved by the current browser session. */
async function loadLatestTask(key: string): Promise<Task | null> {
  const service = key === "antivirus" ? "antivirus" : "integrity";
  const current = selectActiveTask(await readActiveTasks(get, service));
  if (current) {
    window.sessionStorage.setItem(`security-task:${key}`, current.task_id);
    return current;
  }
  return readSavedTask(key, service);
}

/** Loads one terminal task snapshot referenced by the browser session. */
async function readSavedTask(
  key: string,
  service: "antivirus" | "integrity",
): Promise<Task | null> {
  const savedKeys = key === "integrity" ? ["integrity", "baseline"] : [key];
  const id = savedKeys
    .map((savedKey) => window.sessionStorage.getItem(`security-task:${savedKey}`))
    .find((savedID) => savedID !== null);
  if (!id || !/^[a-f0-9]{32}$/.test(id)) return null;
  try {
    return await readTask(get, `/api/security/tasks/${service}/tasks/${encodeURIComponent(id)}`);
  } catch {
    window.sessionStorage.removeItem(`security-task:${key}`);
    return null;
  }
}

/** Follows one task and switches the display to another active task when present. */
async function pollTask(id: string, kind: ServiceTaskKind): Promise<Task> {
  const service = serviceForKind(kind);
  const current = await readTask(
    get,
    `/api/security/tasks/${service}/tasks/${encodeURIComponent(id)}`,
  );
  if (current.state === "queued" || current.state === "running") return current;
  const next = selectActiveTask(await readActiveTasks(get, service));
  if (next) window.sessionStorage.setItem(`security-task:${kind}`, next.task_id);
  return next && next.task_id !== id ? next : current;
}

/** Polls the service activity state and exposes an unsubscribe function. */
function watchServiceActivity(
  kind: ServiceTaskKind,
  setActivity: (activity: ServiceActivity) => void,
): () => void {
  let mounted = true;
  let timer: number;
  const refresh = async (): Promise<void> => {
    const activity = await readServiceActivity(kind);
    if (!mounted) return;
    setActivity(activity);
    timer = window.setTimeout(() => void refresh(), 3000);
  };
  void refresh();
  return () => {
    mounted = false;
    window.clearTimeout(timer);
  };
}

/** Reads whether a service has queued or running tasks without hiding failures. */
async function readServiceActivity(kind: ServiceTaskKind): Promise<ServiceActivity> {
  try {
    return (await readActiveTasks(get, kind)).length === 0 ? "idle" : "busy";
  } catch {
    return "unavailable";
  }
}

/** Maps page-level task kinds to the task type stored by their service. */
function taskKindFor(kind: TaskKind): string {
  if (kind === "antivirus") return "antivirus-scan";
  if (kind === "baseline") return "integrity-baseline";
  return "integrity-check";
}
