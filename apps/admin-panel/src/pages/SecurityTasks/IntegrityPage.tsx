import { SecurityTaskFrame } from "@pages/SecurityTasks/SecurityTaskFrame";
import type { ReactElement } from "react";

/** Hosts the standalone AIDE integrity workflow. */
export const IntegrityPage = (): ReactElement => <SecurityTaskFrame kind="integrity" />;
