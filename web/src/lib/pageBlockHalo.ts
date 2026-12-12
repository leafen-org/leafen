import { useSyncExternalStore } from "react";

/**
 * The page whose page block, in a page open in the body, shows the
 * selection's wash while a menu elsewhere works on that page: a sidebar
 * row's "…" or right-click menu, so the person sees which page the menu is
 * about (the parent open, a child's row menu washes the child's page block
 * in its body, gone as the menu closes). A link's row menu washes the link
 * block itself, by its block ID; a database row's among favorites the row in a table there,
 * by its page, a wash left on once the menu closes (keepPageBlockHaloUntilPress).
 */
let haloPageId: string | null = null;
const listeners = new Set<() => void>();

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

function set(pageId: string | null) {
  if (haloPageId === pageId) return;
  haloPageId = pageId;
  listeners.forEach((listener) => listener());
}

export function showPageBlockHalo(pageId: string) {
  set(pageId);
}

/** Takes the wash away, unless another page's menu put its own since. */
export function hidePageBlockHalo(pageId: string) {
  if (haloPageId === pageId) set(null);
}

/**
 * Leaves the wash on once its menu has closed, until the next press
 * anywhere, as a favorite row's row stays washed in its table after the menu
 * closes, by Escape too, and through a key typed then. Another menu's wash takes its place.
 */
export function keepPageBlockHaloUntilPress(pageId: string) {
  if (haloPageId !== pageId) return;
  const off = () => {
    window.removeEventListener("pointerdown", off, true);
    hidePageBlockHalo(pageId);
  };
  window.addEventListener("pointerdown", off, true);
}

/** Whether the page block of this page shows the wash now. */
export function usePageBlockHalo(pageId: string) {
  return useSyncExternalStore(subscribe, () => haloPageId === pageId, () => false);
}
