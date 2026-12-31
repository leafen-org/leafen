import { useSyncExternalStore } from "react";

/**
 * The database pages the server named on their own — shared with the reader, or a favorite of theirs — since the window
 * opened, each with how many times: with a change of the workspace's list, or in the whole list read again.
 *
 * A reader of such a page that the server gave nothing of, in the trash then, asks anew once it is named after that
 * (useLibraryPages). A row trashed and brought back before the window heard of either is named by a list that had named it
 * all along, so nothing in the list said that what was read of it is no more: it stayed gone from its reader's lists till
 * the window was loaded again.
 */
let named: ReadonlyMap<string, number> = new Map();
const listeners = new Set<() => void>();

export function noteRowsNamedAlone(pageIds: readonly string[]) {
  if (!pageIds.length) return;
  const next = new Map(named);
  for (const id of new Set(pageIds)) next.set(id, (next.get(id) ?? 0) + 1);
  named = next;
  for (const listener of listeners) listener();
}

const subscribe = (listener: () => void) => { listeners.add(listener); return () => { listeners.delete(listener); }; };

export function useRowsNamedAlone() {
  return useSyncExternalStore(subscribe, () => named);
}
