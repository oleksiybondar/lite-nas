import { LanguageSelector, useLanguage } from "@lite-nas/language";
import { UserMenu } from "@lite-nas/profile";
import AppBar from "@mui/material/AppBar";
import Button from "@mui/material/Button";
import Link from "@mui/material/Link";
import Toolbar from "@mui/material/Toolbar";
import type { ReactElement } from "react";
import { Link as RouterLink } from "react-router-dom";
import { MomentsTaskStatus } from "./MomentsTaskStatus";

/** Shows Moments navigation and the same user dropdown used by the admin panel. */
export const MomentsHeader = ({
  username,
  fullName,
  avatarUrl,
  onMine,
  onShared,
  onFriends,
  onProfile,
  onApplicationSettings,
  onBackgroundWorkers,
  onLogout,
}: {
  username: string;
  fullName?: string;
  avatarUrl?: string | null;
  onMine: () => void;
  onShared: () => void;
  onFriends: () => void;
  onProfile: () => void;
  onApplicationSettings: () => void;
  onBackgroundWorkers?: (() => void) | undefined;
  onLogout: () => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  return (
    <AppBar color="transparent" data-testid="app-top-bar" elevation={0} position="sticky">
      <Toolbar sx={{ borderBottom: 1, borderColor: "divider", flexWrap: "wrap", gap: 2 }}>
        <Link
          color="inherit"
          component={RouterLink}
          data-testid="moments-title"
          to="/"
          variant="h6"
          underline="none"
          sx={{ flexGrow: 1 }}
        >
          Moments
        </Link>
        <Button component={RouterLink} data-testid="moments-home-button" to="/">
          {getLabel("common.home")}
        </Button>
        <Button onClick={onMine}>{getLabel("moments.myCollections")}</Button>
        <Button onClick={onShared}>{getLabel("moments.sharedCollections")}</Button>
        <Button data-testid="moments-friends-button" onClick={onFriends}>
          {getLabel("moments.friends.title")}
        </Button>
        <MomentsTaskStatus />
        <LanguageSelector />
        <UserMenu
          login={username}
          fullName={fullName}
          avatarUrl={avatarUrl}
          onProfile={onProfile}
          onApplicationSettings={onApplicationSettings}
          onBackgroundWorkers={onBackgroundWorkers}
          onLogout={onLogout}
        />
      </Toolbar>
    </AppBar>
  );
};
