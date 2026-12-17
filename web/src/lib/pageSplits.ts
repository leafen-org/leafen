import { useCallback, useSyncExternalStore } from "react";
import type { GraphReadResponse } from "@/contentGraph";
import type { Session } from "@/types";
import type { UndoSplitNote } from "@/undoHoldApi";

// The splits a page was left in by a move that couldn't all be taken back,
// as the page's own read says them (GraphReadResponse.splits), for the band
// over the page (components/page/PageSplitBand.tsx). Nothing is asked for
// them: a page with none, as nearly every page, says nothing.

const NONE: readonly UndoSplitNote[] = [];
// By person and page, those with any.
const told = new Map<string, readonly UndoSplitNote[]>();
const listeners = new Set<() => void>();

const keyOf = (session: Session, pageId: string) => `${session.user.id}\u0000${pageId}`;

/** What a page's read says of its splits: its first window, or what its changes changed. */
export function notePageSplits(session: Session, pageId: string, { splits }: Pick<GraphReadResponse, "splits">) {
  const key = keyOf(session, pageId), before = told.get(key);
  if (!splits?.length && !before || JSON.stringify(before) === JSON.stringify(splits)) return;
  if (splits?.length) told.set(key, splits);
  else told.delete(key);
  for (const listener of listeners) listener();
}

/** A page's splits as last read, the last first. */
export function usePageSplits(session: Session, pageId: string): readonly UndoSplitNote[] {
  const key = keyOf(session, pageId);
  const follow = useCallback((listener: () => void) => {
    listeners.add(listener);
    return () => { listeners.delete(listener); };
  }, []);
  return useSyncExternalStore(follow, () => told.get(key) ?? NONE);
}
