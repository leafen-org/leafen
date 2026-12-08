import { useSyncExternalStore } from "react";

// An inline database its reader unlocked for themselves ("잠금" › "잠금
// 해제") is unlocked in every copy of it this tab draws — on the page holding
// it, in its peek, opened alone — until they lock it again or the tab is
// reloaded or closed, as Notion's (seen 2026-12-08 in Chrome, two tabs at two
// times: unlocked in a side peek, the toolbar of the page under it read "다시
// 잠금" at once; kept on opening it alone and coming back; another tab and a
// reload read it locked). The server reads it locked for everyone
// (rowPageDatabaseUnlockedForMe.ts).

const unlocked = new Set<string>();
const listeners = new Set<() => void>();

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/** Unlocks the database for its reader in this tab, or locks it again. */
export function setInlineDatabaseUnlockedForMe(blockId: string, value: boolean) {
  if (unlocked.has(blockId) === value) return;
  if (value) unlocked.add(blockId);
  else unlocked.delete(blockId);
  for (const listener of listeners) listener();
}

/** Whether the reader unlocked the database for themselves in this tab. */
export function useInlineDatabaseUnlockedForMe(blockId: string) {
  return useSyncExternalStore(subscribe, () => unlocked.has(blockId), () => false);
}
