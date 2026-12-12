import { useOpenedAloneDatabaseLock } from "./openedAloneDatabaseLock";

/**
 * Whether an inline database's own lock holds its head opened alone, or alone
 * in a peek, for this reader — its name, icon and cover and its description's words, while
 * whether its description shows stays theirs to change (useDatabaseDescription)
 * — as a full-page database's page lock holds its head. Its lock is its block's
 * "locked" (database_container_lock.go databaseLockedFor), unless the reader
 * unlocked it for themselves in this tab (inlineDatabaseUnlockedForMe.ts,
 * openedAloneDatabaseLock.ts); read locked otherwise, as the server reads it.
 */
export function useInlineDatabaseHeadLocked(database: { blockId: string; locked?: boolean } | null | undefined) {
  const alone = useOpenedAloneDatabaseLock();
  if (!database?.locked) return false;
  return alone?.blockId === database.blockId ? alone.lock.locked && !alone.lock.unlockedForMe : true;
}
