import { useCallback, useEffect, useState } from "react";
import { canManageDocker, type DockerAction, fetchInventory, sendAction } from "./api";
import type { DockerContainer, DockerImage } from "./schemas";

/** Holds authorization and validated inventory for the standalone app. */
export const useDockerManager = () => {
  const [access, setAccess] = useState<"checking" | "allowed" | "denied" | "error">("checking");
  const [containers, setContainers] = useState<DockerContainer[]>([]);
  const [images, setImages] = useState<DockerImage[]>([]);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [errorKey, setErrorKey] = useState("");

  const refresh = useCallback(async (): Promise<void> => {
    setLoading(true);
    setErrorKey("");
    try {
      if (!(await canManageDocker())) {
        setAccess("denied");
        return;
      }
      setAccess("allowed");
      const inventory = await fetchInventory();
      setContainers(inventory.containers);
      setImages(inventory.images);
    } catch {
      setAccess((current) => (current === "checking" ? "error" : current));
      setErrorKey("docker.loadFailed");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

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

  return { access, containers, images, loading, busy, errorKey, refresh, action };
};
