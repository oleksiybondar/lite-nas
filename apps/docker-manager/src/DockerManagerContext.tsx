import {
  createContext,
  type ReactElement,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react";
import {
  canManageDocker,
  createContainer,
  type DockerAction,
  type DockerPruneKind,
  fetchContainers,
  fetchImages,
  fetchNetworks,
  pruneDocker,
  sendAction,
} from "./api";
import type {
  DockerContainer,
  DockerCreatePayload,
  DockerHostInterface,
  DockerImage,
  DockerNetwork,
  DockerView,
} from "./schemas";

/** Loads the selected inventory and updates its corresponding state. */
async function loadDockerView(
  view: DockerView,
  update: {
    containers: (entries: DockerContainer[]) => void;
    images: (entries: DockerImage[]) => void;
    networks: (entries: DockerNetwork[]) => void;
    hostInterfaces: (entries: DockerHostInterface[]) => void;
  },
): Promise<void> {
  switch (view) {
    case "containers":
      update.containers(await fetchContainers());
      break;
    case "images":
      update.images(await fetchImages());
      break;
    case "networks":
      update.networks((await fetchNetworks()).data);
      break;
    case "topology": {
      const [containers, networks] = await Promise.all([fetchContainers(), fetchNetworks()]);
      update.containers(containers);
      update.networks(networks.data);
      update.hostInterfaces(networks.host_interfaces ?? []);
      break;
    }
  }
}

/** Loads and validates the selected inventory and its access state. */
const useDockerInventory = (view: DockerView) => {
  const [access, setAccess] = useState<"checking" | "allowed" | "denied" | "error">("checking");
  const [containers, setContainers] = useState<DockerContainer[]>([]);
  const [images, setImages] = useState<DockerImage[]>([]);
  const [networks, setNetworks] = useState<DockerNetwork[]>([]);
  const [hostInterfaces, setHostInterfaces] = useState<DockerHostInterface[]>([]);
  const [loading, setLoading] = useState(false);
  const [errorKey, setErrorKey] = useState("");
  const [errorDetail, setErrorDetail] = useState("");
  const refresh = useCallback(async (): Promise<void> => {
    setLoading(true);
    setErrorKey("");
    setErrorDetail("");
    try {
      if (!(await canManageDocker())) {
        setAccess("denied");
        return;
      }
      setAccess("allowed");
      await loadDockerView(view, {
        containers: setContainers,
        images: setImages,
        networks: setNetworks,
        hostInterfaces: setHostInterfaces,
      });
    } catch (error) {
      setAccess((current) => (current === "checking" ? "error" : current));
      setErrorKey("docker.loadFailed");
      setErrorDetail(String(error));
    } finally {
      setLoading(false);
    }
  }, [view]);
  useEffect(() => {
    void refresh();
  }, [refresh]);
  return {
    access,
    containers,
    images,
    networks,
    hostInterfaces,
    loading,
    errorKey,
    errorDetail,
    refresh,
    setErrorKey,
  };
};

/** Orders the separate cleanup requests for each control. */
const pruneKinds: Record<DockerPruneKind | "all", DockerPruneKind[]> = {
  containers: ["containers"],
  images: ["images"],
  networks: ["networks"],
  all: ["containers", "images"],
};

/** Runs actions and reloads the selected inventory. */
const useDockerActions = (refresh: () => Promise<void>, setErrorKey: (key: string) => void) => {
  const [busy, setBusy] = useState(false);
  const action = async (kind: DockerAction, id: string): Promise<void> => {
    setBusy(true);
    setErrorKey("");
    try {
      await sendAction(kind, id);
      await refresh();
    } catch {
      setErrorKey("docker.actionFailed");
    } finally {
      setBusy(false);
    }
  };
  const prune = async (kind: DockerPruneKind | "all"): Promise<void> => {
    setBusy(true);
    setErrorKey("");
    try {
      for (const item of pruneKinds[kind]) await pruneDocker(item);
      await refresh();
    } catch {
      setErrorKey("docker.actionFailed");
    } finally {
      setBusy(false);
    }
  };
  const create = async (value: DockerCreatePayload): Promise<boolean> => {
    setBusy(true);
    setErrorKey("");
    try {
      await createContainer(value);
      await refresh();
      return true;
    } catch {
      setErrorKey("docker.actionFailed");
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { busy, action, prune, create };
};

/** Matches container inventory fields against the current in-memory query. */
const matchesContainer = (container: DockerContainer, query: string): boolean =>
  [
    container.names.join(" "),
    container.image,
    container.id,
    container.state,
    container.status,
  ].some((value) => value.toLocaleLowerCase().includes(query));

/** Matches image tags and IDs against the current in-memory query. */
const matchesImage = (image: DockerImage, query: string): boolean =>
  [image.repo_tags?.join(" ") ?? "", image.id].some((value) =>
    value.toLocaleLowerCase().includes(query),
  );

/** Owns inventory, actions, and in-memory search for one embedded view. */
const useDockerManagerState = (view: DockerView) => {
  const inventory = useDockerInventory(view);
  const { busy, action, prune, create } = useDockerActions(
    inventory.refresh,
    inventory.setErrorKey,
  );
  const [search, setSearch] = useState("");
  const query = search.trim().toLocaleLowerCase();
  const containers = useMemo(
    () => inventory.containers.filter((item) => matchesContainer(item, query)),
    [inventory.containers, query],
  );
  const images = useMemo(
    () => inventory.images.filter((item) => matchesImage(item, query)),
    [inventory.images, query],
  );
  const networks = useMemo(
    () =>
      inventory.networks.filter((item) =>
        [item.name, item.id, item.driver, item.scope, ...item.subnets].some((value) =>
          value.toLocaleLowerCase().includes(query),
        ),
      ),
    [inventory.networks, query],
  );
  return {
    access: inventory.access,
    containers,
    images,
    networks,
    hostInterfaces: inventory.hostInterfaces,
    loading: inventory.loading,
    busy,
    errorKey: inventory.errorKey,
    errorDetail: inventory.errorDetail,
    refresh: inventory.refresh,
    action,
    prune,
    create,
    search,
    setSearch,
  };
};

/** Shared Docker inventory contract for the current embedded view. */
type DockerManagerValue = ReturnType<typeof useDockerManagerState>;

const DockerManagerContext = createContext<DockerManagerValue | null>(null);

/** Provides validated Docker inventory and actions to the view components. */
export const DockerManagerProvider = ({
  view,
  children,
}: {
  view: DockerView;
  children: ReactNode;
}): ReactElement => {
  const value = useDockerManagerState(view);
  return <DockerManagerContext.Provider value={value}>{children}</DockerManagerContext.Provider>;
};

/** Reads the Docker inventory provider for the current view. */
export const useDockerManager = (): DockerManagerValue => {
  const value = useContext(DockerManagerContext);
  if (!value) throw new Error("DockerManagerProvider is required");
  return value;
};
