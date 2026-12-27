import { z } from "zod";

/** Supported page sizes for the ZFS inventory views. */
export const zfsInventoryPageSizes = [25, 50, 100, 200] as const;

const pageSizeSchema = z.literal(zfsInventoryPageSizes);
const storageKey = "lite-nas-zfs-inventory-page-size";
const defaultPageSize = 50;

/** Reads the shared browser preference, with a default for missing or invalid values. */
export function readZfsInventoryPageSize(): number {
  try {
    const result = pageSizeSchema.safeParse(Number(localStorage.getItem(storageKey)));
    return result.success ? result.data : defaultPageSize;
  } catch {
    return defaultPageSize;
  }
}

/** Writes a supported page size for all ZFS inventory views on this origin. */
export function saveZfsInventoryPageSize(size: number): void {
  localStorage.setItem(storageKey, String(pageSizeSchema.parse(size)));
}
