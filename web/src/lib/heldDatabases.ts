import { useCallback, useSyncExternalStore } from "react";
import type { GraphReadResponse } from "@/contentGraph";
import type { Session } from "@/types";

// The databases a move stuck on its way back holds that a page taking other
// edits shows, its own or another page's it links, as the page's own read says
// them (GraphReadResponse.heldDatabases, the server's
// undo_hold_database_lock.go): by data source, each read only wherever the
// page shows it till it is back.

const NONE: readonly string[] = [];
// By person and page, those with any.
const told = new Map<string, readonly string[]>();
const listeners = new Set<() => void>();

const keyOf = (principalId: string, pageId: string) => `${principalId}\u0000${pageId}`;

/** What a page's read says of its held databases: its first window, or what its changes changed. */
export function noteHeldDatabases(session: Session, pageId: string, { heldDatabases }: Pick<GraphReadResponse, "heldDatabases">) {
  const key = keyOf(session.user.id, pageId), before = told.get(key) ?? NONE, next = heldDatabases ?? NONE;
  if (before.length === next.length && next.every((id) => before.includes(id))) return;
  if (next.length) told.set(key, next);
  else told.delete(key);
  for (const listener of listeners) listener();
}

/** Whether any of these data sources is held on a page, as last read. */
export function anyDatabaseHeld(session: Session, pageId: string, dataSourceIds: readonly string[]) {
  const held = told.get(keyOf(session.user.id, pageId)) ?? NONE;
  return dataSourceIds.some((id) => held.includes(id));
}

/** The data sources held on a page, as last read. */
export function useHeldDatabases(principalId: string | undefined, pageId: string): readonly string[] {
  const key = keyOf(principalId ?? "", pageId);
  const follow = useCallback((listener: () => void) => {
    listeners.add(listener);
    return () => { listeners.delete(listener); };
  }, []);
  return useSyncExternalStore(follow, () => told.get(key) ?? NONE, () => NONE);
}
