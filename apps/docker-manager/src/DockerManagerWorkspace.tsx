import { useLanguage } from "@lite-nas/language";
import CleaningServicesIcon from "@mui/icons-material/CleaningServices";
import RefreshIcon from "@mui/icons-material/Refresh";
import SearchIcon from "@mui/icons-material/Search";
import {
  Alert,
  Box,
  Button,
  CircularProgress,
  IconButton,
  InputAdornment,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from "@mui/material";
import type { ReactElement } from "react";
import type { DockerPruneKind } from "./api";
import { DockerContainerList } from "./DockerContainerList";
import { DockerCreateDialog } from "./DockerCreateDialog";
import { DockerImageList } from "./DockerImageList";
import { useDockerManager } from "./DockerManagerContext";
import { DockerNetworkList } from "./DockerNetworkList";
import type { DockerView } from "./schemas";

/** The authorized Docker inventory container and its local controls. */
export const DockerManagerWorkspace = ({ view }: { view: DockerView }): ReactElement => {
  const { getLabel } = useLanguage();
  const { loading, errorKey, errorDetail } = useDockerManager();
  return (
    <Stack spacing={2} data-testid="docker-manager-workspace">
      <DockerInventoryControls view={view} />
      {errorKey && (
        <Alert severity="error">
          {getLabel(errorKey)} {errorDetail}
        </Alert>
      )}
      {loading && <CircularProgress aria-label={getLabel("docker.loading")} />}
      {errorKey !== "docker.loadFailed" && (
        <Box hidden={loading}>
          <DockerInventoryResults view={view} />
        </Box>
      )}
    </Stack>
  );
};

/** Filters the current inventory by the entered search text. */
function DockerInventorySearch(): ReactElement {
  const { getLabel } = useLanguage();
  const { search, setSearch } = useDockerManager();
  return (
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
  );
}

/** Keeps search and refresh input behavior with the inventory container. */
const DockerInventoryControls = ({ view }: { view: DockerView }): ReactElement => {
  const { getLabel } = useLanguage();
  const { refresh, loading, busy, prune } = useDockerManager();
  const pruneLabels = {
    containers: "docker.pruneContainers",
    images: "docker.pruneImages",
    networks: "docker.pruneNetworks",
  };
  const confirmPrune = (kind: DockerPruneKind | "all"): void => {
    const keys = {
      containers: "docker.confirmPruneContainers",
      images: "docker.confirmPruneImages",
      networks: "docker.confirmPruneNetworks",
      all: "docker.confirmPruneAll",
    };
    if (window.confirm(getLabel(keys[kind]))) void prune(kind);
  };
  return (
    <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
      <DockerInventorySearch />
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
      {view === "containers" && <DockerCreateDialog />}
      <Button
        startIcon={<CleaningServicesIcon />}
        disabled={loading || busy}
        onClick={() => confirmPrune(view)}
        data-testid={`docker-prune-${view}`}
      >
        {getLabel(pruneLabels[view])}
      </Button>
      {view !== "networks" && (
        <Button
          startIcon={<CleaningServicesIcon />}
          disabled={loading || busy}
          onClick={() => confirmPrune("all")}
        >
          {getLabel("docker.pruneAll")}
        </Button>
      )}
    </Stack>
  );
};

/** Selects the searched inventory cards or a matching empty state. */
const DockerInventoryResults = ({ view }: { view: DockerView }): ReactElement => {
  const { getLabel } = useLanguage();
  const { containers, images, networks, busy, action, search } = useDockerManager();
  const query = search.trim().toLocaleLowerCase();
  const results = { containers, images, networks };
  if (query && results[view].length === 0) {
    return <Typography>{getLabel("docker.noMatches")}</Typography>;
  }
  if (view === "containers") {
    return <DockerContainerList key={query} containers={containers} busy={busy} action={action} />;
  }
  if (view === "networks") {
    return <DockerNetworkList key={query} networks={networks} />;
  }
  return <DockerImageList key={query} images={images} busy={busy} action={action} />;
};
