import { createContext, useSyncExternalStore } from "react";
import type { DatabaseLockControls } from "./databaseStructureLock";

// An inline database drawn alone shows its lock in the bar above it, none in
// its toolbar, as Notion's does: opened alone, after the path in the top bar
// (seen 2026-11-11: "〈page〉 / 〈database〉 🔒 잠금"), as a full-page
// database's page lock shows; in a side or center peek, after the peek's
// "⤡", as a locked page's peek has it (seen 2026-12-08 in Chrome, two tabs at
// two times: "≫ ⤡ | 🔒 잠금", its menu the toolbar's, the page under the
// peek keeping its own toolbar's). The database owns the lock; the bar reads
// it here, and so does its head (databaseHeadLock.ts).

/** The inline database a peek shows alone (PagePeek): its lock is the peek bar's. */
export const PeekedInlineDatabaseContext = createContext<string | null>(null);

type OpenedAloneLock = { blockId: string; lock: DatabaseLockControls };

let current: OpenedAloneLock | null = null;
const listeners = new Set<() => void>();

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/** Says, or with null stops saying, the lock of the database drawn alone. */
export function publishOpenedAloneDatabaseLock(next: OpenedAloneLock | null) {
  if (next === null && current === null) return;
  current = next;
  for (const listener of listeners) listener();
}

/** Takes back what this database said, if it is still what is said. */
export function withdrawOpenedAloneDatabaseLock(blockId: string) {
  if (current?.blockId === blockId) publishOpenedAloneDatabaseLock(null);
}

export function useOpenedAloneDatabaseLock() {
  return useSyncExternalStore(subscribe, () => current, () => null);
}
