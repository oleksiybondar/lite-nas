import { useLanguage } from "@lite-nas/language";
import { useCallback, useEffect, useState } from "react";
import { listDevices, setDevicePolicy } from "./api";
import type { USBDevice } from "./schemas";

/** Loads a validated device snapshot and refreshes after policy changes. */
const useUSBInventory = () => {
  const [allDevices, setAllDevices] = useState<USBDevice[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [isError, setIsError] = useState(false);
  const refresh = useCallback(async (): Promise<void> => {
    setIsLoading(true);
    try {
      setAllDevices(await listDevices());
      setIsError(false);
    } catch {
      setIsError(true);
    } finally {
      setIsLoading(false);
    }
  }, []);
  useEffect(() => {
    void refresh();
  }, [refresh]);
  return { allDevices, isLoading, isError, refresh };
};

/** Keeps filtering and pagination local to the standalone device view. */
const useUSBDeviceView = (allDevices: USBDevice[]) => {
  const [search, setSearchValue] = useState("");
  const [page, setPage] = useState(1);
  const normalizedSearch = search.toLocaleLowerCase();
  const devices = allDevices.filter((device) =>
    [device.id, device.product, device.hash, device.name, device.state, device.attributes]
      .join(" ")
      .toLocaleLowerCase()
      .includes(normalizedSearch),
  );
  const pageCount = Math.max(1, Math.ceil(devices.length / 20));
  const currentPage = Math.min(page, pageCount);
  return {
    devices,
    page: currentPage,
    pageCount,
    search,
    setPage,
    setSearch: (next: string) => {
      setSearchValue(next);
      setPage(1);
    },
    visibleDevices: devices.slice((currentPage - 1) * 20, currentPage * 20),
  };
};

/** Owns USBGuard confirmation and submits validated authorization decisions. */
export const useUSBDevices = () => {
  const { getLabel } = useLanguage();
  const { allDevices, isLoading, isError, refresh } = useUSBInventory();
  const view = useUSBDeviceView(allDevices);
  const [actionError, setActionError] = useState("");
  const [pending, setPending] = useState("");
  const [permanent, setPermanent] = useState(false);
  const [confirmation, setConfirmation] = useState<{
    device: USBDevice;
    action: "allow" | "block";
  } | null>(null);
  const runAction = async (device: USBDevice, action: "allow" | "block"): Promise<void> => {
    setPending(device.id);
    setActionError("");
    try {
      await setDevicePolicy(device, action, permanent);
      await refresh();
      setConfirmation(null);
    } catch (error) {
      setActionError("admin.usbDevices.actionFailed");
      throw new Error(getLabel("admin.usbDevices.actionFailed"), { cause: error });
    } finally {
      setPending("");
    }
  };
  return {
    ...view,
    actionError,
    closeConfirmation: () => setConfirmation(null),
    confirmation,
    isError,
    isLoading,
    pending,
    permanent,
    requestAction: (device: USBDevice, action: "allow" | "block") =>
      setConfirmation({ device, action }),
    runAction,
    setPermanent,
    totalDevices: allDevices.length,
  };
};
