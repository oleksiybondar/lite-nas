import { useLanguage } from "@lite-nas/language";
import DeleteSweepRoundedIcon from "@mui/icons-material/DeleteSweepRounded";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Card from "@mui/material/Card";
import CardContent from "@mui/material/CardContent";
import Chip from "@mui/material/Chip";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useMomentsOperations } from "./MomentsOperationsContext";
import type { MomentsQueue } from "./schemas";

/** Presents the visible queue snapshot and the administrator clear-pending action. */
export function BackgroundTasksPage({
  isAdministrator,
}: {
  isAdministrator: boolean;
}): ReactElement {
  const { getLabel } = useLanguage();
  const { queue, queueLoadingFailed, actionFailed, cleared } = useMomentsOperations();
  return (
    <Box
      data-testid="background-tasks-page"
      sx={{ mx: "auto", maxWidth: 1100, p: 3, width: "100%" }}
    >
      <Stack spacing={2.5}>
        <Box>
          <Typography data-testid="background-tasks-title" variant="h4">
            {getLabel("moments.backgroundTasks.title")}
          </Typography>
          {isAdministrator && (
            <Typography color="text.secondary" sx={{ mt: 1 }}>
              {getLabel("moments.backgroundTasks.description")}
            </Typography>
          )}
        </Box>
        <QueuePageAlerts
          isAdministrator={isAdministrator}
          loadingFailed={queueLoadingFailed}
          actionFailed={actionFailed}
          cleared={cleared}
        />
        <QueueCard queue={queue} isAdministrator={isAdministrator} />
      </Stack>
    </Box>
  );
}

/** Shows access and queue action feedback above the task snapshot. */
function QueuePageAlerts({
  isAdministrator,
  loadingFailed,
  actionFailed,
  cleared,
}: {
  isAdministrator: boolean;
  loadingFailed: boolean;
  actionFailed: boolean;
  cleared: number | null;
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <>
      {loadingFailed && (
        <Alert severity="error">{getLabel("moments.backgroundTasks.loadFailed")}</Alert>
      )}
      {isAdministrator && actionFailed && (
        <Alert severity="error">{getLabel("moments.backgroundTasks.actionFailed")}</Alert>
      )}
      {cleared !== null && (
        <Alert severity="success">
          {getLabel("moments.backgroundTasks.cleared").replace("{count}", String(cleared))}
        </Alert>
      )}
    </>
  );
}

/** Renders the persistent queue and its clear-pending action. */
function QueueCard({
  queue,
  isAdministrator,
}: {
  queue: MomentsQueue;
  isAdministrator: boolean;
}): ReactElement {
  const { clearQueue } = useMomentsOperations();
  const entries = [
    ...(queue.running ?? []).map((item) => ({ ...item, running: true })),
    ...queue.items.map((item) => ({ ...item, running: false })),
  ];
  return (
    <QueueSnapshot
      entries={entries}
      pendingCount={queue.items.length}
      onClear={isAdministrator ? clearQueue : undefined}
    />
  );
}

/** Displays queue controls, an empty state, or its running and pending rows. */
function QueueSnapshot({
  entries,
  pendingCount,
  onClear,
}: {
  entries: Array<MomentsQueue["items"][number] & { running: boolean }>;
  pendingCount: number;
  onClear: (() => Promise<void>) | undefined;
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Card data-testid="background-tasks-queue">
      <CardContent>
        <Stack spacing={2}>
          <Stack alignItems="center" direction="row" justifyContent="space-between">
            <Typography variant="h6">{getLabel("moments.backgroundTasks.queue")}</Typography>
            {onClear && (
              <Button
                disabled={pendingCount === 0}
                onClick={() => void onClear()}
                startIcon={<DeleteSweepRoundedIcon />}
                variant="outlined"
              >
                {getLabel("moments.backgroundTasks.clear")}
              </Button>
            )}
          </Stack>
          {entries.length === 0 ? (
            <Typography color="text.secondary">
              {getLabel("moments.backgroundTasks.empty")}
            </Typography>
          ) : (
            entries.map((entry) => <QueueRow key={entry.id} entry={entry} />)
          )}
        </Stack>
      </CardContent>
    </Card>
  );
}

/** Shows a queue entry's identity, state, and creation time. */
function QueueRow({
  entry,
}: {
  entry: MomentsQueue["items"][number] & { running: boolean };
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Stack
      key={entry.id}
      alignItems={{ sm: "center" }}
      direction={{ sm: "row", xs: "column" }}
      gap={1}
      data-test-class="background-task-row"
    >
      <Typography sx={{ flex: 1, minWidth: 0, overflowWrap: "anywhere" }} variant="body2">
        {getLabel(`moments.backgroundTasks.types.${entry.type}`)} · {entry.galleryName} ·{" "}
        {entry.user}
        {entry.force ? ` · ${getLabel("moments.backgroundTasks.force")}` : ""}
      </Typography>
      <Typography
        data-test-class="background-task-worker"
        color="text.secondary"
        variant="body2"
        sx={{ minWidth: { sm: 160 } }}
      >
        {getLabel("moments.backgroundTasks.worker")}:{" "}
        {getLabel(`moments.backgroundTasks.workers.${entry.worker}`)}
      </Typography>
      <Chip
        color={entry.running ? "primary" : "default"}
        label={getLabel(
          entry.running ? "moments.backgroundTasks.running" : "moments.backgroundTasks.pending",
        )}
        size="small"
      />
      <Typography color="text.secondary" variant="caption">
        {entry.createdAt}
      </Typography>
    </Stack>
  );
}
