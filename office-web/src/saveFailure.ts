// Why a save failed, as the editor's head and the band under it say it, with what the person can do: what keeps it from
// the drive is in the refusal the drive answered (internal/drive/wopi). The editor tries again by itself all the while
// (saves.ts), and it is said no more once one goes through. Where the drive can't be reached nothing of it is said here:
// the head's card tells of working without a connection, which is of use then alone.
import { useCallback, useState } from "react";
import type { MessageKey } from "./i18n";
import { Refusal } from "./refusals";
import type { SaveState } from "./saves";
import { LockedElsewhere, NewerVersion, Unreached } from "./wopi";

export type SaveFailure = {
  why: MessageKey;
  /** Where the person can do something about it, and what that is called. */
  go?: { at: string; label: MessageKey };
};

const storage: SaveFailure = { why: "saveFailed.storage", go: { at: "/drive/quota", label: "saveFailed.seeStorage" } };
const byReason: Record<string, SaveFailure> = {
  storageQuotaExceeded: storage,
  uploadTooLarge: { why: "saveFailed.tooLarge" },
  teamDriveFileLimitExceeded: { why: "saveFailed.driveFull" },
  domainPolicy: { why: "saveFailed.policy" },
  fileCreationDisabled: { why: "saveFailed.policy" },
};
const byStatus: Record<number, SaveFailure> = {
  401: { why: "saveFailed.signIn" }, 403: { why: "saveFailed.permission" }, 404: { why: "saveFailed.permission" }, 409: { why: "saveFailed.elsewhere" },
  413: byReason.uploadTooLarge, 501: { why: "saveFailed.permission" }, 507: storage,
};

/** What to say of a save that failed; null where the drive couldn't be reached. */
function failureOf(error: unknown): SaveFailure | null {
  if (error instanceof Unreached) return null;
  if (error instanceof LockedElsewhere || error instanceof NewerVersion) return byStatus[409];
  if (error instanceof Refusal) {
    // A server paused, moved or standing by says so in its own band (ServerBand.tsx).
    if (error.status === 503) return null;
    return byReason[error.reason] ?? byStatus[error.status] ?? { why: "saveFailed.server" };
  }
  return { why: "saveFailed.server" };
}

/** How an editor's file is kept, as its saves tell it (saves.ts keepSaves), and why it isn't where a save failed: said on while it is tried again, till one is through or fails by something else. */
export function useSaveState(): { state: SaveState; failing: SaveFailure | null; told: (now: SaveState, why?: unknown) => void } {
  const [state, setState] = useState<SaveState>("saved");
  const [failing, setFailing] = useState<SaveFailure | null>(null);
  const told = useCallback((now: SaveState, why?: unknown) => {
    setState(now);
    if (now !== "saving") setFailing(now === "failed" ? failureOf(why) : null);
  }, []);
  return { state, failing, told };
}
