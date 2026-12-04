import { z } from "zod";

/** Supported page sizes for Docker inventories. */
export const dockerInventoryPageSizes = [25, 50, 100, 200] as const;

const pageSizeSchema = z.literal(dockerInventoryPageSizes);
const storageKeys = {
  containers: "lite-nas-docker-inventory-page-size",
  images: "lite-nas-docker-images-page-size",
  networks: "lite-nas-docker-networks-page-size",
};

/** Docker inventory views with independent browser preferences. */
type DockerInventoryView = keyof typeof storageKeys;
const defaultPageSize = 50;

/** Reads the shared browser preference, with a default for missing or invalid values. */
export function readDockerInventoryPageSize(view: DockerInventoryView): number {
  try {
    const result = pageSizeSchema.safeParse(Number(localStorage.getItem(storageKeys[view])));
    return result.success ? result.data : defaultPageSize;
  } catch {
    return defaultPageSize;
  }
}

/** Writes a supported page size for Docker inventories on this origin. */
export function saveDockerInventoryPageSize(view: DockerInventoryView, size: number): void {
  localStorage.setItem(storageKeys[view], String(pageSizeSchema.parse(size)));
}
