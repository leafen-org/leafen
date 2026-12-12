import { useSyncExternalStore } from "react";

/**
 * Whether the folded desktop sidebar floats out over the page — "out", or
 * "leaving" as it slides back in its floating place —
 * while the pointer rests on the bar's ☰ or on the floating sidebar: it slides out the moment the
 * pointer comes onto the ☰ and back the moment it leaves them both; the
 * window's edge alone opens nothing. A press of the ☰ unfolds the sidebar
 * instead (endSidebarPeek).
 */
export type SidebarPeek = "out" | "leaving" | null;

let peek: SidebarPeek = null;
let timer = 0;
const listeners = new Set<() => void>();

// Room to go from the ☰ down to the sidebar under it without its going back.
const FROM_BUTTON_MS = 120;
// The sidebar's own fold (SidebarChrome.module.css), which it slides back with.
const SLIDE_MS = 200;

function setPeek(next: SidebarPeek) {
  window.clearTimeout(timer);
  if (peek === next) return;
  peek = next;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

function slideBack() {
  if (peek !== "out") return;
  setPeek("leaving");
  timer = window.setTimeout(() => setPeek(null), SLIDE_MS);
}

/** Whether the folded sidebar floats out now. */
export function useSidebarPeek() {
  return useSyncExternalStore(subscribe, () => peek, () => null);
}

/** The pointer came onto the ☰ or the floating sidebar: it floats out, or stays. */
export function holdSidebarPeek() {
  setPeek("out");
}

/** The pointer left the ☰ (`fromButton`) or the floating sidebar: it goes back unless the pointer comes onto the other. */
export function releaseSidebarPeek(fromButton: boolean) {
  window.clearTimeout(timer);
  if (fromButton) timer = window.setTimeout(slideBack, FROM_BUTTON_MS);
  else slideBack();
}

/** The sidebar unfolded or the ☰ was pressed: nothing floats. */
export function endSidebarPeek() {
  setPeek(null);
}
