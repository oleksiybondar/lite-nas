import { useLanguage } from "@lite-nas/language";
import { PreferencesPageHeader, PreferencesTabs } from "@lite-nas/settings";
import PsychologyRoundedIcon from "@mui/icons-material/PsychologyRounded";
import QueueRoundedIcon from "@mui/icons-material/QueueRounded";
import Box from "@mui/material/Box";
import Stack from "@mui/material/Stack";
import Tab from "@mui/material/Tab";
import type { ReactElement } from "react";
import { useNavigate } from "react-router-dom";
import { AIModelsPage } from "./AIModelsPage";
import { BackgroundTasksPage } from "./BackgroundTasksPage";
import { MomentsOperationsProvider } from "./MomentsOperationsContext";

/** Groups model controls and the background queue under the worker preference navigation. */
export function WorkerPreferencesPage({
  isAdministrator,
  tab,
}: {
  isAdministrator: boolean;
  tab: "ai-models" | "background-tasks";
}): ReactElement {
  const { getLabel } = useLanguage();
  const navigate = useNavigate();
  return (
    <Stack spacing={3} data-testid="worker-preferences-page" sx={{ width: "100%" }}>
      <PreferencesPageHeader
        title={getLabel("moments.backgroundTasks.preferencesTitle")}
        summary={getLabel(
          isAdministrator
            ? "moments.backgroundTasks.preferencesDescription"
            : "moments.backgroundTasks.description",
        )}
      />
      <Stack direction={{ sm: "row", xs: "column" }} spacing={3}>
        <PreferencesTabs
          label={getLabel("moments.backgroundTasks.tabs")}
          layout="sidebar"
          value={tab}
          onChange={(value) => navigate(`/settings/workers/${value}`)}
        >
          {isAdministrator && (
            <Tab
              icon={<PsychologyRoundedIcon />}
              iconPosition="start"
              label={getLabel("moments.aiModels.title")}
              value="ai-models"
            />
          )}
          <Tab
            icon={<QueueRoundedIcon />}
            iconPosition="start"
            label={getLabel("moments.backgroundTasks.title")}
            value="background-tasks"
          />
        </PreferencesTabs>
        <Box sx={{ flex: 1, minWidth: 0, maxWidth: 1100 }}>
          {tab === "ai-models" ? (
            <MomentsOperationsProvider enabled={isAdministrator} section="models">
              <AIModelsPage isAdministrator={isAdministrator} />
            </MomentsOperationsProvider>
          ) : (
            <MomentsOperationsProvider enabled section="queue">
              <BackgroundTasksPage isAdministrator={isAdministrator} />
            </MomentsOperationsProvider>
          )}
        </Box>
      </Stack>
    </Stack>
  );
}
