import { SecurityTaskFrame } from "@pages/SecurityTasks/SecurityTaskFrame";
import type { ReactElement } from "react";

/** Hosts the standalone ClamAV workflow. */
export const AntivirusPage = (): ReactElement => <SecurityTaskFrame kind="antivirus" />;
