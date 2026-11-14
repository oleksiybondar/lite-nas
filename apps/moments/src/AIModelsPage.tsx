import { useLanguage } from "@lite-nas/language";
import AutorenewRoundedIcon from "@mui/icons-material/AutorenewRounded";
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

/** Shows administrator controls and runtime facts for the configured Moments models. */
export const AIModelsPage = ({ isAdministrator }: { isAdministrator: boolean }): ReactElement => {
  const { getLabel } = useLanguage();
  const {
    models,
    modelsLoadingFailed: loadFailed,
    actionFailed: reloadFailed,
    reloading,
    reload,
  } = useMomentsOperations();

  return (
    <Box data-testid="ai-models-page" sx={{ mx: "auto", maxWidth: 1100, p: 3, width: "100%" }}>
      <Stack spacing={2.5}>
        <Box>
          <Typography data-testid="ai-models-title" variant="h4">
            {getLabel("moments.aiModels.title")}
          </Typography>
          <Typography color="text.secondary" sx={{ mt: 1 }}>
            {getLabel("moments.aiModels.description")}
          </Typography>
        </Box>
        {!isAdministrator ? (
          <Alert severity="error">{getLabel("moments.aiModels.adminOnly")}</Alert>
        ) : null}
        <ModelPageAlerts
          isAdministrator={isAdministrator}
          loadFailed={loadFailed}
          reloadFailed={reloadFailed}
        />
        {isAdministrator &&
          models.map((model) => (
            <ModelCard key={model.id} model={model} reloading={reloading} reload={reload} />
          ))}
      </Stack>
    </Box>
  );
};

/** Displays access and request errors for the administrator model page. */
function ModelPageAlerts({
  isAdministrator,
  loadFailed,
  reloadFailed,
}: {
  isAdministrator: boolean;
  loadFailed: boolean;
  reloadFailed: boolean;
}): ReactElement | null {
  const { getLabel } = useLanguage();
  if (!isAdministrator)
    return <Alert severity="error">{getLabel("moments.aiModels.adminOnly")}</Alert>;
  return (
    <>
      {loadFailed && <Alert severity="error">{getLabel("moments.aiModels.loadFailed")}</Alert>}
      {reloadFailed && <Alert severity="error">{getLabel("moments.aiModels.reloadFailed")}</Alert>}
    </>
  );
}

/** Shows one model's runtime facts and its reload action. */
function ModelCard({
  model,
  reloading,
  reload,
}: {
  model: ReturnType<typeof useMomentsOperations>["models"][number];
  reloading: string | null;
  reload: (id: "blip" | "embedding") => Promise<void>;
}): ReactElement {
  return (
    <Card key={model.id} data-test-class="ai-model-card" data-test-name={model.id}>
      <CardContent>
        <Stack alignItems={{ sm: "center" }} direction={{ sm: "row", xs: "column" }} gap={2}>
          <ModelDetails model={model} />
          <ModelReloadButton model={model} reloading={reloading} reload={reload} />
        </Stack>
      </CardContent>
    </Card>
  );
}

/** Shows the model name, runtime state, and reported runtime details. */
function ModelDetails({
  model,
}: {
  model: ReturnType<typeof useMomentsOperations>["models"][number];
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Box sx={{ flex: 1, minWidth: 0 }}>
      <Stack alignItems="center" direction="row" gap={1}>
        <Typography variant="h6">{getLabel(`moments.aiModels.${model.id}`)}</Typography>
        <ModelStatusChip model={model} />
      </Stack>
      <Stack direction="row" flexWrap="wrap" gap={2} sx={{ mt: 1 }}>
        <Typography color="text.secondary" variant="body2">
          {getLabel("moments.aiModels.version")}: {model.version || "—"}
        </Typography>
        {model.variant && (
          <Typography color="text.secondary" variant="body2">
            {getLabel("moments.aiModels.variant")}: {model.variant}
          </Typography>
        )}
        <Typography color="text.secondary" variant="body2">
          {getLabel("moments.aiModels.processes")}: {model.processes}
        </Typography>
      </Stack>
      {model.lastError && (
        <Typography color="error" sx={{ mt: 1, overflowWrap: "anywhere" }} variant="body2">
          {getLabel("moments.aiModels.lastError")}: {model.lastError}
        </Typography>
      )}
    </Box>
  );
}

/** Displays a model's localized status and matching severity color. */
function ModelStatusChip({
  model,
}: {
  model: ReturnType<typeof useMomentsOperations>["models"][number];
}): ReactElement {
  const { getLabel } = useLanguage();
  let color: "success" | "error" | "default" = "default";
  if (model.status === "running") color = "success";
  if (model.status === "failed") color = "error";
  return <Chip color={color} label={getLabel(`moments.aiModels.${model.status}`)} size="small" />;
}

/** Starts or reloads a model and reflects the current request state. */
function ModelReloadButton({
  model,
  reloading,
  reload,
}: {
  model: ReturnType<typeof useMomentsOperations>["models"][number];
  reloading: string | null;
  reload: (id: "blip" | "embedding") => Promise<void>;
}): ReactElement {
  const { getLabel } = useLanguage();
  const action = model.status === "failed" ? "start" : "reload";
  return (
    <Button
      data-test-class="ai-model-reload-button"
      data-test-name={model.id}
      disabled={!model.reloadSupported || reloading !== null}
      onClick={() => void reload(model.id)}
      startIcon={<AutorenewRoundedIcon />}
      variant="outlined"
    >
      {getLabel(`moments.aiModels.${reloading === model.id ? "reloading" : action}`)}
    </Button>
  );
}
