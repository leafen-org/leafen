import { useEffect, useRef } from "react";

// A database page's body edited here by the person reading it: whatever shows
// its row shows it last edited now, by them, as a value edit does ("최종 편집
// 일시" turns with a body edit).
const listeners = new Set<(rowId: string) => void>();
// Whether an open row's body holds anything, told as it is written: a list the row isn't read with — "내 작업" beside its
// task — draws its empty document or its lined one as the page is now.
const contentListeners = new Set<(rowId: string, hasContent: boolean) => void>();

export function tellRowContent(rowId: string, hasContent: boolean) {
  for (const listener of contentListeners) listener(rowId, hasContent);
}

/** Hears whether each row's body open here holds anything, until the given stop. */
export function followRowContent(listener: (rowId: string, hasContent: boolean) => void) {
  contentListeners.add(listener);
  return () => { contentListeners.delete(listener); };
}

export function noteRowBodyEdited(rowId: string) {
  for (const listener of listeners) listener(rowId);
}

/** Hears each row whose body is edited here. */
export function useRowBodyEdits(onEdited: (rowId: string) => void) {
  const latest = useRef(onEdited);
  latest.current = onEdited;
  useEffect(() => {
    const hear = (rowId: string) => latest.current(rowId);
    listeners.add(hear);
    return () => { listeners.delete(hear); };
  }, []);
}
