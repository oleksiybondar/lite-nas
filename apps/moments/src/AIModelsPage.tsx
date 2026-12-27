import { useLanguage } from "@lite-nas/language";
import AutorenewRoundedIcon from "@mui/icons-material/AutorenewRounded";
import EjectRoundedIcon from "@mui/icons-material/EjectRounded";
import RestartAltRoundedIcon from "@mui/icons-material/RestartAltRounded";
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
    modelsLoadingFailed: loadFailed,
    actionFailed: reloadFailed,
    upgradeFailed,
    unloadFailed,
    restartFailed,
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
          restartFailed={restartFailed}
          upgradeFailed={upgradeFailed}
        />
        {isAdministrator && unloadFailed && (
          <Alert severity="error">{getLabel("moments.aiModels.unloadFailed")}</Alert>
        )}
        {isAdministrator && <ModelCards />}
      </Stack>
    </Box>
  );
};

/** Renders the model cards with the current operation state. */
function ModelCards(): ReactElement {
  const { models, reloading, upgrading, reload, upgrade, unloading, unload, restarting, restart } =
    useMomentsOperations();
  return (
    <>
      {models.map((model) => (
        <ModelCard
          key={model.id}
          model={model}
          reloading={reloading}
          upgrading={upgrading}
          reload={reload}
          upgrade={upgrade}
          unloading={unloading}
          unload={unload}
          restarting={restarting}
          restart={restart}
        />
      ))}
    </>
  );
}

/** Displays access and request errors for the administrator model page. */
function ModelPageAlerts({
  isAdministrator,
  loadFailed,
  reloadFailed,
  restartFailed,
  upgradeFailed,
}: {
  isAdministrator: boolean;
  loadFailed: boolean;
  reloadFailed: boolean;
  restartFailed: boolean;
  upgradeFailed: boolean;
}): ReactElement | null {
  const { getLabel } = useLanguage();
  if (!isAdministrator)
    return <Alert severity="error">{getLabel("moments.aiModels.adminOnly")}</Alert>;
  return (
    <>
      {loadFailed && <Alert severity="error">{getLabel("moments.aiModels.loadFailed")}</Alert>}
      {reloadFailed && <Alert severity="error">{getLabel("moments.aiModels.reloadFailed")}</Alert>}
      {restartFailed && (
        <Alert severity="error">{getLabel("moments.aiModels.restartFailed")}</Alert>
      )}
      {upgradeFailed && (
        <Alert severity="error">{getLabel("moments.aiModels.upgradeFailed")}</Alert>
      )}
    </>
  );
}

/** Shows one model's runtime facts and its reload action. */
function ModelCard({
  model,
  reloading,
  upgrading,
  reload,
  upgrade,
  unloading,
  unload,
  restarting,
  restart,
}: {
  model: ReturnType<typeof useMomentsOperations>["models"][number];
  reloading: string | null;
  upgrading: string | null;
  reload: (id: "caption" | "embedding") => Promise<void>;
  upgrade: () => Promise<void>;
  unloading: string | null;
  unload: ReturnType<typeof useMomentsOperations>["unload"];
  restarting: string | null;
  restart: ReturnType<typeof useMomentsOperations>["restart"];
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Card key={model.id} data-test-class="ai-model-card" data-test-name={model.id}>
      <CardContent>
        <Stack alignItems={{ sm: "center" }} direction={{ sm: "row", xs: "column" }} gap={2}>
          <ModelDetails model={model} />
          <Stack direction="row" flexWrap="wrap" gap={1}>
            <Button
              data-test-class="ai-model-unload-button"
              data-test-name={model.id}
              disabled={
                !model.configured || reloading !== null || upgrading !== null || unloading !== null
              }
              onClick={() => void unload(model.id)}
              startIcon={<EjectRoundedIcon />}
              variant="outlined"
            >
              {getLabel(
                unloading === model.id ? "moments.aiModels.unloading" : "moments.aiModels.unload",
              )}
            </Button>
            <ModelRestartButton
              model={model}
              restarting={restarting}
              restart={restart}
              busy={reloading !== null || upgrading !== null || unloading !== null}
            />
            <ModelReloadButton
              model={model}
              reloading={reloading}
              upgrading={upgrading}
              reload={reload}
              unloading={unloading !== null}
            />
            {model.upgradeSupported && (
              <ModelUpgradeButton
                model={model}
                upgrading={upgrading}
                reloading={reloading}
                upgrade={upgrade}
                unloading={unloading !== null}
              />
            )}
          </Stack>
        </Stack>
      </CardContent>
    </Card>
  );
}

/** Restarts one configured service and shows its pending state. */
function ModelRestartButton({
  model,
  restarting,
  restart,
  busy,
}: {
  model: ReturnType<typeof useMomentsOperations>["models"][number];
  restarting: string | null;
  restart: ReturnType<typeof useMomentsOperations>["restart"];
  busy: boolean;
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Button
      data-test-class="ai-model-service-restart-button"
      data-test-name={model.id}
      disabled={!model.configured || restarting !== null || busy}
      onClick={() => void restart(model.id)}
      startIcon={<RestartAltRoundedIcon />}
      variant="outlined"
    >
      {getLabel(
        restarting === model.id
          ? "moments.aiModels.restartingService"
          : "moments.aiModels.restartService",
      )}
    </Button>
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
      {model.upgradeError && (
        <Typography color="error" sx={{ mt: 1, overflowWrap: "anywhere" }} variant="body2">
          {getLabel("moments.aiModels.upgradeFailed")}: {model.upgradeError}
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
  upgrading,
  reload,
  unloading,
}: {
  model: ReturnType<typeof useMomentsOperations>["models"][number];
  reloading: string | null;
  upgrading: string | null;
  reload: (id: "caption" | "embedding") => Promise<void>;
  unloading: boolean;
}): ReactElement | null {
  const { getLabel } = useLanguage();
  const modelId = model.id;
  if (modelId === "translate" || model.status === "failed") return null;
  return (
    <Button
      data-test-class="ai-model-reload-button"
      data-test-name={model.id}
      disabled={!model.reloadSupported || reloading !== null || upgrading !== null || unloading}
      onClick={() => void reload(modelId)}
      startIcon={<AutorenewRoundedIcon />}
      variant="outlined"
    >
      {getLabel(`moments.aiModels.${reloading === model.id ? "reloading" : "reload"}`)}
    </Button>
  );
}

/** Requests an upstream revision update for an ONNX model and reports its progress. */
function ModelUpgradeButton({
  model,
  upgrading,
  reloading,
  upgrade,
  unloading,
}: {
  model: ReturnType<typeof useMomentsOperations>["models"][number];
  upgrading: string | null;
  reloading: string | null;
  upgrade: () => Promise<void>;
  unloading: boolean;
}): ReactElement {
  const { getLabel } = useLanguage();
  const isUpgrading = upgrading === model.id || model.upgradeStatus === "upgrading";
  return (
    <Button
      data-test-class="ai-model-upgrade-button"
      data-test-name={model.id}
      disabled={
        !model.upgradeSupported ||
        isUpgrading ||
        upgrading !== null ||
        reloading !== null ||
        unloading
      }
      onClick={() => void upgrade()}
      startIcon={<AutorenewRoundedIcon />}
      variant="contained"
    >
      {getLabel(isUpgrading ? "moments.aiModels.upgrading" : "moments.aiModels.upgrade")}
    </Button>
  );
}
