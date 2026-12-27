import { Alert, Button, LinearProgress, Stack, Typography } from "@mui/material";
import type { ReactElement, ReactNode } from "react";
import { useBackgroundTask } from "./BackgroundTaskContext";

/** Props for reusable start and optional cancel actions. */
export interface BackgroundTaskActionsProps {
  /** Accessible text on the start button. */
  startLabel: string;
  /** Accessible text on the optional cancel button. */
  cancelLabel?: string;
  /** True while the tracked task is active. */
  active: boolean;
  /** Disables actions while surrounding task history is loading. */
  disabled?: boolean;
  /** Starts or retries the service-owned task. */
  onStart: () => void;
  /** Requests service-owned cancellation when provided. */
  onCancel?: () => void;
}

/** Props for the reusable active-task progress indicator and status region. */
export interface BackgroundTaskProgressProps {
  /** True while the tracked task is active. */
  active: boolean;
  /** Accessible progress label supplied by the application. */
  label: string;
  /** Measured percentage, or null when only indeterminate progress is known. */
  value?: number | null;
  /** Application-owned status text, counters, or result details. */
  children?: ReactNode;
}

/** Props for rendering every queued or running task from a service. */
export interface BackgroundTaskQueueProps<Task> {
  /** Localized heading for this service's active task list. */
  title: string;
  /** Localized text shown before the first active-task response. */
  loadingLabel: string;
  /** Localized text shown when active-task retrieval fails. */
  errorLabel: string;
  /** Renders one service-owned task snapshot. */
  renderTask: (task: Task, index: number) => ReactNode;
}

/** Renders localized-by-caller start and optional cancel controls. */
export function BackgroundTaskActions({
  startLabel,
  cancelLabel,
  active,
  disabled = false,
  onStart,
  onCancel,
}: BackgroundTaskActionsProps): ReactElement {
  const { busy } = useBackgroundTask<unknown>();
  return (
    <Stack direction="row" spacing={1}>
      <Button disabled={disabled || busy || active} onClick={onStart}>
        {startLabel}
      </Button>
      {active && cancelLabel && onCancel && (
        <Button disabled={busy} onClick={onCancel}>
          {cancelLabel}
        </Button>
      )}
    </Stack>
  );
}

/** Shows task details and indeterminate or measured active-task progress. */
export function BackgroundTaskProgress({
  active,
  label,
  value = null,
  children,
}: BackgroundTaskProgressProps): ReactElement {
  const percent = value === null ? null : Math.max(0, Math.min(100, value));
  return (
    <Stack spacing={1}>
      {children}
      {active && (
        <LinearProgress
          aria-label={label}
          variant={percent === null ? "indeterminate" : "determinate"}
          value={percent ?? undefined}
        />
      )}
    </Stack>
  );
}

/** Renders the provider's latest queued and running task snapshots. */
export function BackgroundTaskQueue<Task>({
  title,
  loadingLabel,
  errorLabel,
  renderTask,
}: BackgroundTaskQueueProps<Task>): ReactElement | null {
  const { activeTasks, activeTasksLoading, activeTasksError } = useBackgroundTask<Task>();
  if (!activeTasksLoading && !activeTasksError && activeTasks.length === 0) return null;
  return (
    <Stack spacing={1} data-testid="background-task-queue">
      <Typography variant="h6">{title}</Typography>
      {activeTasksLoading && <Typography>{loadingLabel}</Typography>}
      {activeTasksError && (
        <Alert severity="error" role="alert">
          {errorLabel}
        </Alert>
      )}
      <Stack spacing={1} role="list" aria-label={title}>
        {activeTasks.map(renderTask)}
      </Stack>
    </Stack>
  );
}
