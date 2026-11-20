import { useLanguage } from "@lite-nas/language";
import RefreshIcon from "@mui/icons-material/Refresh";
import SearchIcon from "@mui/icons-material/Search";
import {
  Alert,
  CircularProgress,
  IconButton,
  InputAdornment,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from "@mui/material";
import type { ReactElement } from "react";
import { DockerContainerList } from "./DockerContainerList";
import { DockerImageList } from "./DockerImageList";
import { useDockerManager } from "./DockerManagerContext";
import type { DockerView } from "./schemas";

/** The authorized Docker inventory container and its local controls. */
export const DockerManagerWorkspace = ({ view }: { view: DockerView }): ReactElement => {
  const { getLabel } = useLanguage();
  const { loading, errorKey, errorDetail } = useDockerManager();
  return (
    <Stack spacing={2} data-testid="docker-manager-workspace">
      <DockerInventoryControls />
      {errorKey && (
        <Alert severity="error">
          {getLabel(errorKey)} {errorDetail}
        </Alert>
      )}
      {loading && <CircularProgress aria-label={getLabel("docker.loading")} />}
      {!loading && errorKey !== "docker.loadFailed" && <DockerInventoryResults view={view} />}
    </Stack>
  );
};

/** Keeps search and refresh input behavior with the inventory container. */
const DockerInventoryControls = (): ReactElement => {
  const { getLabel } = useLanguage();
  const { search, setSearch, refresh, loading, busy } = useDockerManager();
  return (
    <Stack direction="row" spacing={1} alignItems="center">
      <TextField
        label={getLabel("docker.search")}
        name="dockerSearch"
        size="small"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
        data-testid="docker-search"
        sx={{ flex: 1, maxWidth: 480 }}
        InputProps={{
          startAdornment: (
            <InputAdornment position="start">
              <SearchIcon />
            </InputAdornment>
          ),
        }}
      />
      <Tooltip title={getLabel("docker.refresh")}>
        <span>
          <IconButton
            aria-label={getLabel("docker.refresh")}
            onClick={() => void refresh()}
            disabled={loading || busy}
            data-testid="docker-refresh-button"
          >
            <RefreshIcon />
          </IconButton>
        </span>
      </Tooltip>
    </Stack>
  );
};

/** Selects the searched inventory cards or a matching empty state. */
const DockerInventoryResults = ({ view }: { view: DockerView }): ReactElement => {
  const { getLabel } = useLanguage();
  const { containers, images, busy, action, search } = useDockerManager();
  if (search.trim() && (view === "containers" ? containers.length === 0 : images.length === 0)) {
    return <Typography>{getLabel("docker.noMatches")}</Typography>;
  }
  if (view === "containers") {
    return <DockerContainerList containers={containers} busy={busy} action={action} />;
  }
  return <DockerImageList images={images} busy={busy} action={action} />;
};
