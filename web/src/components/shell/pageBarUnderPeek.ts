import { useSyncExternalStore } from "react";

// Whether a side peek lies over the page bar's end: the page gives it its
// room (usePeekRoom), on a screen that isn't a phone's.
let underPeek = false;
const listeners = new Set<() => void>();

function subscribe(onChange: () => void) {
  listeners.add(onChange);
  return () => { listeners.delete(onChange); };
}

/** Tells the page's bar whether a side peek lies over its end (usePeekRoom). */
export function tellPageBarUnderPeek(next: boolean) {
  if (underPeek === next) return;
  underPeek = next;
  for (const listener of listeners) listener();
}

/**
 * Whether a side peek lies over the page bar's end, which the bar's path
 * marks on itself (TopBarPath): a mark on the shell alone, read by a rule
 * over each of the path's pieces, had the browser work out every style in
 * the app again as the peek opened, the page laid out anew in the press that
 * opened it (some 100 ms of a row's "열기" at CPU ×2).
 */
export function usePageBarUnderPeek(): boolean {
  return useSyncExternalStore(subscribe, () => underPeek, () => false);
}
