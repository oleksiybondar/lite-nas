// biome-ignore-all lint/complexity/noExcessiveCognitiveComplexity: tab content and its feedback stay together in the settings screen.

import { MFASettingsPanel, PasswordChangePanel } from "@lite-nas/authentication";
import { useLanguage } from "@lite-nas/language";
import { ProfilePreferencesPanel, writeProfileAvatar } from "@lite-nas/profile";
import { PreferencesPageHeader, PreferencesTabs } from "@lite-nas/settings";
import { type ThemeMode, ThemePreferencesPanel } from "@lite-nas/theme";
import AutoAwesomeIcon from "@mui/icons-material/AutoAwesome";
import CollectionsIcon from "@mui/icons-material/Collections";
import FlagIcon from "@mui/icons-material/Flag";
import ManageAccountsIcon from "@mui/icons-material/ManageAccounts";
import MiscellaneousServicesIcon from "@mui/icons-material/MiscellaneousServices";
import PaletteIcon from "@mui/icons-material/Palette";
import SecurityIcon from "@mui/icons-material/Security";
import Box from "@mui/material/Box";
import FormControlLabel from "@mui/material/FormControlLabel";
import Stack from "@mui/material/Stack";
import Switch from "@mui/material/Switch";
import Tab from "@mui/material/Tab";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useState } from "react";
import { z } from "zod";
import { AuxiliaryServicesSettings } from "./AuxiliaryServicesSettings";
import {
  momentsMFAEndpoint,
  refreshSession,
  replyPasswordChange,
  request,
  startPasswordChange,
} from "./api";
import { SearchCalibration } from "./SearchCalibration";
import {
  carouselMaxPreviewsSchema,
  carouselPreloadCountSchema,
  imageConcurrencySchema,
  imageUiCooldownSchema,
  type momentsFeatureFlagsSchema,
  searchSubmitCooldownSchema,
} from "./schemas";

/** Settings sections exposed in the Moments preferences sidebar. */
const settingsViewSchema = z.enum([
  "profile",
  "security",
  "appearance",
  "gallery",
  "feature-flags",
  "auxiliary-services",
  "ai",
  "ai-search",
]);
export type SettingsView = z.infer<typeof settingsViewSchema>;

/** Shows profile, appearance, gallery, and feature flag preferences in one tabbed settings area. */
// biome-ignore lint/complexity/noExcessiveLinesPerFunction: sidebar tabs keep the three related preference sections in one screen.
export const Settings = ({
  view,
  onViewChange,
  isAdministrator,
  username,
  avatarUrl,
  fallbackAvatarUrl,
  mode,
  message,
  onModeChange,
  onSaveMode,
  maxConcurrent,
  imageUiCooldownMs,
  carouselMaxPreviews,
  carouselPreloadCount,
  featureFlags,
  galleryMessage,
  onMaxConcurrentChange,
  onImageUiCooldownChange,
  onCarouselMaxPreviewsChange,
  onCarouselPreloadCountChange,
  onFeatureFlagsChange,
}: {
  view: SettingsView;
  isAdministrator: boolean;
  onViewChange: (view: SettingsView) => void;
  username: string;
  avatarUrl: string | null;
  fallbackAvatarUrl?: string | null;
  mode: ThemeMode;
  message: string | null;
  onModeChange: (value: ThemeMode) => void;
  onSaveMode: (value: ThemeMode) => void;
  maxConcurrent: number;
  imageUiCooldownMs: number;
  carouselMaxPreviews: number;
  carouselPreloadCount: number;
  featureFlags: z.infer<typeof momentsFeatureFlagsSchema>;
  galleryMessage: string | null;
  onMaxConcurrentChange: (value: number) => void;
  onImageUiCooldownChange: (value: number) => void;
  onCarouselMaxPreviewsChange: (value: number) => void;
  onCarouselPreloadCountChange: (value: number) => void;
  onFeatureFlagsChange: (value: z.infer<typeof momentsFeatureFlagsSchema>) => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const [savedMode, setSavedMode] = useState(mode);
  const [avatarMessage, setAvatarMessage] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const upload = async (file: File | undefined): Promise<void> => {
    if (!file) return;
    setBusy(true);
    try {
      await writeProfileAvatar(
        (path, image) => request(path, { method: "PUT", body: image }),
        file,
      );
      window.dispatchEvent(new Event("lite-nas-avatar-updated"));
      setAvatarMessage(getLabel("profile.avatarSaved"));
    } catch {
      setAvatarMessage(getLabel("profile.avatarSaveFailed"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Stack spacing={3} data-testid="moments-settings" sx={{ width: "100%" }}>
      <PreferencesPageHeader
        title={getLabel("moments.settings.title")}
        summary={getLabel("moments.settings.summary")}
      />
      <Stack direction={{ xs: "column", sm: "row" }} spacing={3} alignItems="stretch">
        <PreferencesTabs
          label={getLabel("moments.settings.tabs")}
          layout="sidebar"
          value={view}
          onChange={(next) => {
            const parsed = settingsViewSchema.safeParse(next);
            if (parsed.success) onViewChange(parsed.data);
          }}
        >
          <Tab
            icon={<ManageAccountsIcon />}
            iconPosition="start"
            label={getLabel("moments.settings.profile")}
            value="profile"
          />
          <Tab
            icon={<SecurityIcon />}
            iconPosition="start"
            label={getLabel("moments.settings.security")}
            value="security"
          />
          <Tab
            icon={<PaletteIcon />}
            iconPosition="start"
            label={getLabel("moments.settings.appearance")}
            value="appearance"
          />
          <Tab
            icon={<CollectionsIcon />}
            iconPosition="start"
            label={getLabel("moments.settings.gallery")}
            value="gallery"
          />
          <Tab
            icon={<FlagIcon />}
            iconPosition="start"
            label={getLabel("moments.settings.featureFlags")}
            value="feature-flags"
          />
          {isAdministrator && (
            <Tab
              data-testid="moments-auxiliary-services-tab"
              icon={<MiscellaneousServicesIcon />}
              iconPosition="start"
              label={getLabel("moments.auxiliary.title")}
              value="auxiliary-services"
            />
          )}
          {isAdministrator && (
            <Tab
              icon={<AutoAwesomeIcon />}
              iconPosition="start"
              label={getLabel("moments.searchCalibration.title")}
              value="ai-search"
            />
          )}
          {isAdministrator && (
            <Tab
              icon={<AutoAwesomeIcon />}
              iconPosition="start"
              label={getLabel("moments.auxiliary.aiTitle")}
              value="ai"
            />
          )}
        </PreferencesTabs>
        <Box sx={{ flex: 1, minWidth: 0, maxWidth: 900 }}>
          {view === "auxiliary-services" && isAdministrator && <AuxiliaryServicesSettings />}
          {view === "ai" && isAdministrator && <AuxiliaryServicesSettings models />}
          {view === "ai-search" && isAdministrator && <SearchCalibration />}
          {view === "profile" && (
            <Stack spacing={3}>
              <ProfilePreferencesPanel
                username={username}
                avatarUrl={avatarUrl}
                fallbackAvatarUrl={fallbackAvatarUrl}
                busy={busy}
                message={avatarMessage}
                onAvatarSelected={(file) => void upload(file)}
              />
            </Stack>
          )}
          {view === "security" && (
            <Stack spacing={3} data-testid="moments-security-settings">
              <Typography variant="h5">{getLabel("moments.settings.security")}</Typography>
              <MFASettingsPanel endpoint={momentsMFAEndpoint} refreshSession={refreshSession} />
              <PasswordChangePanel onStart={startPasswordChange} onReply={replyPasswordChange} />
            </Stack>
          )}
          {view === "appearance" && (
            <ThemePreferencesPanel
              appName="Moments"
              availableTemplates={["default"]}
              error={message}
              isChanged={mode !== savedMode}
              mode={mode}
              source="user"
              templateName="default"
              showSourceAndTemplate={false}
              onApply={() => {
                setSavedMode(mode);
                onSaveMode(mode);
              }}
              onCancel={() => onModeChange(savedMode)}
              onModeChange={onModeChange}
              onSourceChange={() => undefined}
              onTemplateChange={() => undefined}
            />
          )}
          {view === "gallery" && (
            <Stack spacing={2}>
              <Typography variant="h5">{getLabel("moments.settings.gallery")}</Typography>
              <Typography color="text.secondary" variant="body2">
                {getLabel("moments.settings.galleryHint")}
              </Typography>
              <TextField
                label={getLabel("moments.settings.maxConcurrent")}
                type="number"
                value={maxConcurrent}
                inputProps={{ min: 1, max: 20 }}
                onChange={(event) => {
                  const result = imageConcurrencySchema.safeParse(Number(event.target.value));
                  if (result.success) onMaxConcurrentChange(result.data);
                }}
                sx={{ maxWidth: 320 }}
              />
              <TextField
                label={getLabel("moments.settings.imageUiCooldown")}
                helperText={getLabel("moments.settings.imageUiCooldownHint")}
                type="number"
                value={imageUiCooldownMs}
                inputProps={{ min: 0, max: 5000, step: 100 }}
                onChange={(event) => {
                  const result = imageUiCooldownSchema.safeParse(Number(event.target.value));
                  if (result.success) onImageUiCooldownChange(result.data);
                }}
                sx={{ maxWidth: 320 }}
              />
              <TextField
                label={getLabel("moments.settings.carouselMaxPreviews")}
                type="number"
                value={carouselMaxPreviews}
                inputProps={{ min: 4, max: 200 }}
                onChange={(event) => {
                  const result = carouselMaxPreviewsSchema.safeParse(Number(event.target.value));
                  if (result.success) onCarouselMaxPreviewsChange(result.data);
                }}
                sx={{ maxWidth: 320 }}
              />
              <TextField
                label={getLabel("moments.settings.carouselPreloadCount")}
                helperText={getLabel("moments.settings.carouselPreloadCountHint")}
                type="number"
                value={carouselPreloadCount}
                inputProps={{ min: 1, max: 20 }}
                onChange={(event) => {
                  const result = carouselPreloadCountSchema.safeParse(Number(event.target.value));
                  if (result.success) onCarouselPreloadCountChange(result.data);
                }}
                sx={{ maxWidth: 320 }}
              />
              {galleryMessage && <Typography color="error">{galleryMessage}</Typography>}
            </Stack>
          )}
          {view === "feature-flags" && (
            <Stack spacing={2}>
              <Typography variant="h5">{getLabel("moments.settings.featureFlags")}</Typography>
              <Typography color="text.secondary" variant="body2">
                {getLabel("moments.settings.featureFlagsHint")}
              </Typography>
              <FormControlLabel
                control={
                  <Switch
                    checked={featureFlags.disableE5Vectors}
                    onChange={(event) =>
                      onFeatureFlagsChange({
                        ...featureFlags,
                        disableE5Vectors: event.target.checked,
                      })
                    }
                  />
                }
                label={getLabel("moments.settings.disableE5Vectors")}
              />
              <FormControlLabel
                control={
                  <Switch
                    checked={featureFlags.disableImmediateSearch}
                    onChange={(event) =>
                      onFeatureFlagsChange({
                        ...featureFlags,
                        disableImmediateSearch: event.target.checked,
                      })
                    }
                  />
                }
                label={getLabel("moments.settings.disableImmediateSearch")}
              />
              <TextField
                label={getLabel("moments.settings.searchSubmitCooldown")}
                helperText={getLabel("moments.settings.searchSubmitCooldownHint")}
                type="number"
                value={featureFlags.searchSubmitCooldownMs}
                inputProps={{ min: 0, max: 60000, step: 1 }}
                onChange={(event) => {
                  const result = searchSubmitCooldownSchema.safeParse(Number(event.target.value));
                  if (result.success)
                    onFeatureFlagsChange({ ...featureFlags, searchSubmitCooldownMs: result.data });
                }}
                sx={{ maxWidth: 320 }}
              />
              {galleryMessage && <Typography color="error">{galleryMessage}</Typography>}
            </Stack>
          )}
        </Box>
      </Stack>
    </Stack>
  );
};
