import { BackupRestorePageContent } from "@pages/BackupRestorePageContent";
import { BackupRestoreProvider } from "@providers/BackupRestoreProvider";
import type { ReactElement } from "react";

/** Mounts the snapshot and restore workflow under its domain state provider. */
export const BackupRestorePage = (): ReactElement => (
  <BackupRestoreProvider>
    <BackupRestorePageContent />
  </BackupRestoreProvider>
);
