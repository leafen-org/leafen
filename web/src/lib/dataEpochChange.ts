import { request } from "@/apiTransport";
import type { Session } from "@/types";

/**
 * When the server's data took the history it is in now, and why
 * (data_epoch_cause.go): a backup restored, a restore undone, a standby or
 * replica that took over, another server's data moved in, the server reset
 * to an empty one; "" when the server didn't note why (one noted before it
 * kept causes).
 */
export type DataEpochChange = {
  epoch: string;
  /** Unix milliseconds. */
  changedAt: number;
  cause: "" | "restore" | "undo" | "takeover" | "move" | "reset";
};

/** Reads it, for the question about this device's copies (ServerRestoredDialog). */
export function readDataEpochChange(session: Session, signal?: AbortSignal) {
  return request<DataEpochChange>("/data-epoch", { signal }, session);
}
