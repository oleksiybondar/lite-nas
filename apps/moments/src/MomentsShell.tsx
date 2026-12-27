// biome-ignore-all lint/complexity/noExcessiveLinesPerFunction: shell navigation stays together for gallery and settings views.
// biome-ignore-all lint/complexity/noExcessiveCognitiveComplexity: shell view routing stays explicit for the current screens.

import { useLanguage } from "@lite-nas/language";
import type { ThemeMode } from "@lite-nas/theme";
import Box from "@mui/material/Box";
import Container from "@mui/material/Container";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useEffect, useRef, useState } from "react";
import { Navigate, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import {
  loadGallerySettings,
  loadMomentsConfig,
  logout,
  saveGallerySettings,
  saveSharedMode,
} from "./api";
import { FriendsPage } from "./FriendsPage";
import { GalleryFeed, type GalleryFeedScope } from "./GalleryFeed";
import { GalleryRoute } from "./GalleryRoute";
import { MomentsHeader } from "./MomentsHeader";
import { MomentsLayout } from "./MomentsLayout";
import { Settings, type SettingsView } from "./Settings";
import type { Me } from "./schemas";
import {
  carouselMaxPreviewsSchema,
  carouselPreloadCountSchema,
  defaultCarouselMaxPreviews,
  defaultCarouselPreloadCount,
  defaultImageUiCooldownMs,
  imageConcurrencySchema,
  imageUiCooldownSchema,
  momentsFeatureFlagsSchema,
} from "./schemas";
import { useProfileAvatar } from "./useProfileAvatar";
import { WorkerPreferencesPage } from "./WorkerPreferencesPage";

/** Feed routes retain the same scope names used by the gallery query. */
const feedRoutes: Record<string, GalleryFeedScope> = {
  "/": "home",
  "/mine": "mine",
  "/shared": "shared",
};

/** Settings URLs select the matching sidebar tab. */
const settingsRoutes: Record<string, SettingsView> = {
  "/settings/profile": "profile",
  "/settings/security": "security",
  "/settings/appearance": "appearance",
  "/settings/gallery": "gallery",
  "/settings/feature-flags": "feature-flags",
  "/settings/auxiliary-services": "auxiliary-services",
  "/settings/ai": "ai",
  "/settings/ai-search": "ai-search",
};

/** Provides the authenticated header, live gallery views, and shared settings. */
export const MomentsShell = ({
  me,
  mode,
  onModeChange,
  onSignedOut,
}: {
  me: Me;
  mode: ThemeMode;
  onModeChange: (mode: ThemeMode) => void;
  onSignedOut: () => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const navigate = useNavigate();
  const location = useLocation();
  const scope = feedRoutes[location.pathname] ?? "home";
  const settingsView = settingsRoutes[location.pathname] ?? "appearance";
  const [workingDir, setWorkingDir] = useState<string | null>(null);
  const [configError, setConfigError] = useState(false);
  const [maxConcurrent, setMaxConcurrent] = useState(() => {
    const stored = Number(window.localStorage.getItem("moments-image-concurrency"));
    const parsed = imageConcurrencySchema.safeParse(stored);
    return parsed.success ? parsed.data : 10;
  });
  const [imageUiCooldownMs, setImageUiCooldownMs] = useState(defaultImageUiCooldownMs);
  const [carouselMaxPreviews, setCarouselMaxPreviews] = useState(defaultCarouselMaxPreviews);
  const [carouselPreloadCount, setCarouselPreloadCount] = useState(defaultCarouselPreloadCount);
  const [featureFlags, setFeatureFlags] = useState(() => momentsFeatureFlagsSchema.parse({}));
  const [message, setMessage] = useState<string | null>(null);
  const [galleryMessage, setGalleryMessage] = useState<string | null>(null);
  const galleryChanged = useRef(false);
  const avatar = useProfileAvatar();
  const isAdministrator = me.roles.some((role) =>
    ["admin", "sudo"].includes(role.trim().toLowerCase()),
  );

  const visibleSettings = Object.entries(settingsRoutes).filter(
    ([, tab]) =>
      isAdministrator || (tab !== "auxiliary-services" && tab !== "ai" && tab !== "ai-search"),
  );

  useEffect(() => {
    let active = true;
    void loadMomentsConfig()
      .then((path) => {
        if (active) setWorkingDir(path);
      })
      .catch(() => {
        if (active) setConfigError(true);
      });
    return () => {
      active = false;
    };
  }, []);

  useEffect(() => {
    let active = true;
    void loadGallerySettings().then((settings) => {
      if (active && !galleryChanged.current) {
        setMaxConcurrent(settings.maxConcurrentImageLoads);
        setImageUiCooldownMs(settings.imageUiCooldownMs);
        setCarouselMaxPreviews(settings.carouselMaxPreviews);
        setCarouselPreloadCount(settings.carouselPreloadCount);
        setFeatureFlags(settings.featureFlags);
      }
    });
    return () => {
      active = false;
    };
  }, []);

  const showFeed = (scope: GalleryFeedScope): void => {
    navigate(scope === "home" ? "/" : `/${scope}`);
  };

  const saveMode = async (value: ThemeMode): Promise<void> => {
    try {
      await saveSharedMode(value);
      setMessage(null);
    } catch {
      setMessage(getLabel("language.saveFailed"));
    }
  };
  const onLogout = async (): Promise<void> => {
    try {
      await logout();
      onSignedOut();
    } catch {
      setMessage(getLabel("moments.settings.logoutFailed"));
    }
  };

  return (
    <MomentsLayout
      header={
        <MomentsHeader
          username={me.user.login}
          fullName={me.user.full_name}
          avatarUrl={avatar ?? me.user.avatar_url}
          onMine={() => showFeed("mine")}
          onShared={() => showFeed("shared")}
          onFriends={() => navigate("/friends")}
          onProfile={() => navigate("/settings/profile")}
          onApplicationSettings={() => navigate("/settings/appearance")}
          onBackgroundWorkers={() =>
            navigate(
              isAdministrator
                ? "/settings/workers/ai-models"
                : "/settings/workers/background-tasks",
            )
          }
          onLogout={() => void onLogout()}
        />
      }
    >
      <Container
        maxWidth={false}
        sx={{
          py: 2,
          width: "100%",
          flex: "1 0 auto",
          minHeight: 0,
          boxSizing: "border-box",
          display: "flex",
          flexDirection: "column",
        }}
      >
        {configError && (
          <Typography color="error">{getLabel("moments.settings.configFailed")}</Typography>
        )}
        <Routes>
          <Route
            path="/settings/workers/ai-models"
            element={
              isAdministrator ? (
                <WorkerPreferencesPage isAdministrator={isAdministrator} tab="ai-models" />
              ) : (
                <Navigate replace to="/settings/workers/background-tasks" />
              )
            }
          />
          <Route
            path="/settings/workers/background-tasks"
            element={
              <WorkerPreferencesPage isAdministrator={isAdministrator} tab="background-tasks" />
            }
          />
          {["/", "/mine", "/shared"].map((path) => (
            <Route
              key={path}
              path={path}
              element={
                <Box data-testid="moments-home">
                  {workingDir ? (
                    <GalleryFeed
                      key={scope}
                      scope={scope}
                      userId={me.user.id}
                      workingDir={workingDir}
                      disableE5Vectors={featureFlags.disableE5Vectors}
                      disableImmediateSearch={featureFlags.disableImmediateSearch}
                      searchSubmitCooldownMs={featureFlags.searchSubmitCooldownMs}
                      onOpen={(gallery) => navigate(`/galleries/${gallery.id}`)}
                    />
                  ) : (
                    !configError && <Typography>{getLabel("moments.loading")}</Typography>
                  )}
                </Box>
              }
            />
          ))}
          <Route
            path="/galleries/:id"
            element={
              <GalleryRoute
                userId={me.user.id}
                maxConcurrent={maxConcurrent}
                imageUiCooldownMs={imageUiCooldownMs}
                carouselMaxPreviews={carouselMaxPreviews}
                carouselPreloadCount={carouselPreloadCount}
                workingDir={workingDir ?? "/home"}
              />
            }
          />
          <Route path="/friends" element={<FriendsPage />} />
          <Route path="/settings/friends" element={<Navigate to="/friends" replace />} />
          {visibleSettings.map(([path, tab]) => (
            <Route
              key={tab}
              path={path}
              element={
                <Settings
                  view={settingsView}
                  isAdministrator={isAdministrator}
                  onViewChange={(value) => navigate(`/settings/${value}`)}
                  username={me.user.login}
                  avatarUrl={avatar}
                  fallbackAvatarUrl={me.user.avatar_url}
                  mode={mode}
                  message={message}
                  onModeChange={onModeChange}
                  onSaveMode={(value) => void saveMode(value)}
                  maxConcurrent={maxConcurrent}
                  imageUiCooldownMs={imageUiCooldownMs}
                  carouselMaxPreviews={carouselMaxPreviews}
                  carouselPreloadCount={carouselPreloadCount}
                  featureFlags={featureFlags}
                  galleryMessage={galleryMessage}
                  onMaxConcurrentChange={(value) => {
                    galleryChanged.current = true;
                    setMaxConcurrent(value);
                    void saveGallerySettings({
                      maxConcurrentImageLoads: value,
                      imageUiCooldownMs,
                      carouselMaxPreviews,
                      carouselPreloadCount,
                      featureFlags,
                    })
                      .then(() => setGalleryMessage(null))
                      .catch(() => setGalleryMessage(getLabel("language.saveFailed")));
                  }}
                  onImageUiCooldownChange={(value) => {
                    const parsed = imageUiCooldownSchema.safeParse(value);
                    if (!parsed.success) return;
                    galleryChanged.current = true;
                    setImageUiCooldownMs(parsed.data);
                    void saveGallerySettings({
                      maxConcurrentImageLoads: maxConcurrent,
                      imageUiCooldownMs: parsed.data,
                      carouselMaxPreviews,
                      carouselPreloadCount,
                      featureFlags,
                    })
                      .then(() => setGalleryMessage(null))
                      .catch(() => setGalleryMessage(getLabel("language.saveFailed")));
                  }}
                  onCarouselMaxPreviewsChange={(value) => {
                    const parsed = carouselMaxPreviewsSchema.safeParse(value);
                    if (!parsed.success) return;
                    galleryChanged.current = true;
                    setCarouselMaxPreviews(parsed.data);
                    void saveGallerySettings({
                      maxConcurrentImageLoads: maxConcurrent,
                      imageUiCooldownMs,
                      carouselMaxPreviews: parsed.data,
                      carouselPreloadCount,
                      featureFlags,
                    })
                      .then(() => setGalleryMessage(null))
                      .catch(() => setGalleryMessage(getLabel("language.saveFailed")));
                  }}
                  onCarouselPreloadCountChange={(value) => {
                    const parsed = carouselPreloadCountSchema.safeParse(value);
                    if (!parsed.success) return;
                    galleryChanged.current = true;
                    setCarouselPreloadCount(parsed.data);
                    void saveGallerySettings({
                      maxConcurrentImageLoads: maxConcurrent,
                      imageUiCooldownMs,
                      carouselMaxPreviews,
                      carouselPreloadCount: parsed.data,
                      featureFlags,
                    })
                      .then(() => setGalleryMessage(null))
                      .catch(() => setGalleryMessage(getLabel("language.saveFailed")));
                  }}
                  onFeatureFlagsChange={(value) => {
                    const parsed = momentsFeatureFlagsSchema.safeParse(value);
                    if (!parsed.success) return;
                    setFeatureFlags(parsed.data);
                    void saveGallerySettings({
                      maxConcurrentImageLoads: maxConcurrent,
                      imageUiCooldownMs,
                      carouselMaxPreviews,
                      carouselPreloadCount,
                      featureFlags: parsed.data,
                    })
                      .then(() => setGalleryMessage(null))
                      .catch(() => setGalleryMessage(getLabel("language.saveFailed")));
                  }}
                />
              }
            />
          ))}
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </Container>
    </MomentsLayout>
  );
};
