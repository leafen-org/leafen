import { useSyncExternalStore } from "react";

/**
 * Whether the folded desktop sidebar floats out over the page — "out", or
 * "leaving" as it slides back in its floating place —
 * while the pointer rests on the bar's ☰ or on the floating sidebar: it slides out the moment the
 * pointer comes onto the ☰ and back the moment it leaves them both; the
 * window's edge alone opens nothing. A press of the ☰ unfolds the sidebar
 * instead (endSidebarPeek). A menu or a window opened from it keeps it out;
 * once that closes it goes back unless the pointer is over the ☰ or the
 * sidebar: over the menu's line that was pressed the pointer had left them
 * long before, and never left them again. What is pressed in it — its edge
 * drawn wider, a page carried along its list or out of it — keeps it out
 * till it is let go, wherever the pointer has gone, and then the same.
 */
export type SidebarPeek = "out" | "leaving" | null;

let peek: SidebarPeek = null;
let timer = 0;
const listeners = new Set<() => void>();

// Room to go from the ☰ down to the sidebar under it without its going back, and for what a menu's line opens to be open.
const FROM_BUTTON_MS = 120;
// The sidebar's own fold (SidebarChrome.module.css), which it slides back with.
const SLIDE_MS = 200;

// Where the pointer last was while the sidebar floats out, how many menus and windows opened from it are open, whether
// a press begun in it is still held, and what looks again, shortly, whether it goes back, set while it floats.
let pointer: { x: number; y: number } | null = null;
let windows = 0;
let pressed = false;
let lookAgain: (() => void) | null = null, stopWatching: (() => void) | null = null;

const places = () => [document.querySelector("[data-app-sidebar]"), document.querySelector("[data-topbar-sidebar-toggle]")];

function pointerOver() {
  if (!pointer) return true;
  const { x, y } = pointer, at = document.elementFromPoint(x, y);
  return places().some((place) => {
    // Its edge's handle, which a drag of it ends on, stands partly past it.
    if (at && place?.contains(at)) return true;
    const box = place?.getBoundingClientRect();
    return box && x >= box.left && x < box.right && y >= box.top && y < box.bottom;
  });
}

function watch() {
  let waiting = 0;
  const look = () => { waiting ||= window.setTimeout(() => { waiting = 0; if (!pointerOver()) slideBack(); }, FROM_BUTTON_MS); };
  const inside = (event: PointerEvent) => places().some((place) => place?.contains(event.target as Node | null));
  const letGo = () => { if (pressed) { pressed = false; look(); } };
  const moved = (event: PointerEvent) => {
    pointer = { x: event.clientX, y: event.clientY };
    // One let go where nothing told of it, outside the window say.
    if (event.buttons === 0) letGo();
    if (!inside(event)) look();
  };
  const press = (event: PointerEvent) => { pressed = inside(event); };
  const end = (event: PointerEvent) => { pointer = { x: event.clientX, y: event.clientY }; letGo(); };
  const heard = new AbortController(), options = { capture: true, passive: true, signal: heard.signal };
  window.addEventListener("pointermove", moved, options);
  window.addEventListener("pointerdown", press, options);
  window.addEventListener("pointerup", end, options);
  window.addEventListener("pointercancel", letGo, options);
  lookAgain = look;
  return () => { heard.abort(); window.clearTimeout(waiting); pressed = false; pointer = lookAgain = null; };
}

/** Heard as a menu or a window opened from the sidebar opens (OpenedFromHere); what it gives, as that closes. */
export function sidebarWindowOpened() {
  windows += 1;
  return () => { windows -= 1; lookAgain?.(); };
}

function setPeek(next: SidebarPeek) {
  window.clearTimeout(timer);
  if (peek === next) return;
  peek = next;
  stopWatching?.();
  stopWatching = next === "out" ? watch() : null;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

function slideBack() {
  if (peek !== "out" || windows || pressed) return;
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

/** The pointer left the ☰: the floating sidebar goes back unless the pointer comes onto it. */
export function releaseSidebarPeekFromButton() {
  window.clearTimeout(timer);
  timer = window.setTimeout(slideBack, FROM_BUTTON_MS);
}

/** The pointer left the floating sidebar, at `left`: it goes back, unless what came between them stands over it — a drag's shield, as what it carried is let go. */
export function releaseSidebarPeek(left: { clientX: number; clientY: number }) {
  window.clearTimeout(timer);
  pointer = { x: left.clientX, y: left.clientY };
  if (pointerOver()) lookAgain?.();
  else slideBack();
}

/** The sidebar unfolded or the ☰ was pressed: nothing floats. */
export function endSidebarPeek() {
  setPeek(null);
}
