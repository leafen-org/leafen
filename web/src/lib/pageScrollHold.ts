import { useLayoutEffect, useRef } from "react";
import { SCROLL_HELD_ATTRIBUTE } from "./useWindowedRows";

// A page's scroll ([data-page-scroll]) held still while something hangs over
// it: a panel docked beside it (useDockedPanelTop) or a database bar's window
// (overlayKinds' popover). Each holder holds its page until it lets go, the
// page held while any one does; its scrollbar's room is kept while any of
// them asks for it.
const holders = new Map<HTMLElement, Map<object, boolean>>();
const holding = new WeakMap<object, HTMLElement>();

function settle(page: HTMLElement) {
  const asked = holders.get(page);
  if (!asked?.size) {
    holders.delete(page);
    page.style.removeProperty("scrollbar-gutter");
    page.style.removeProperty("overflow-y");
    page.removeAttribute(SCROLL_HELD_ATTRIBUTE);
    return;
  }
  if ([...asked.values()].some(Boolean)) page.style.setProperty("scrollbar-gutter", "stable");
  else page.style.removeProperty("scrollbar-gutter");
  page.style.setProperty("overflow-y", "hidden");
  // Still what scrolls the lists drawn in it meanwhile (useWindowedRows).
  page.setAttribute(SCROLL_HELD_ATTRIBUTE, "");
}

/**
 * Holds `page` still for `holder`, keeping its scrollbar's room where `room`
 * (whether it scrolls or not; where scrollbars overlay the page they take
 * none), and lets go of the page it held before; null lets go.
 */
export function holdPageScroll(holder: object, page: HTMLElement | null, room = true) {
  const before = holding.get(holder);
  if (before && before !== page) {
    holders.get(before)?.delete(holder);
    holding.delete(holder);
    settle(before);
  }
  if (!page) return;
  holding.set(holder, page);
  const asked = holders.get(page) ?? new Map<object, boolean>();
  asked.set(holder, room);
  holders.set(page, asked);
  settle(page);
}

/** The page's scroll the first of `parts` is drawn in, if any is in one. */
export function pageScrollOf(parts: ReadonlyArray<Element | null | undefined>): HTMLElement | null {
  for (const part of parts) {
    const page = part?.isConnected ? part.closest<HTMLElement>("[data-page-scroll]") : null;
    if (page) return page;
  }
  return null;
}

/**
 * Holds the page a window opens over — the first of `parts`, the window and
 * what it hangs from, drawn in a page's scroll — until the returned call. A
 * page that shows its scrollbar keeps its room, the bar gone from it; one too
 * short to scroll takes none, so nothing under the window moves.
 */
export function holdPageUnderWindow(holder: object, parts: ReadonlyArray<Element | null | undefined>): (() => void) | undefined {
  const page = pageScrollOf(parts);
  if (!page) return undefined;
  holdPageScroll(holder, page, page.scrollHeight > page.clientHeight);
  return () => holdPageScroll(holder, null);
}

/** Holds the page under `parts`, read as it opens, while `open` (holdPageUnderWindow). */
export function useHeldPageUnder(open: boolean, parts: () => ReadonlyArray<Element | null | undefined>) {
  const read = useRef(parts);
  read.current = parts;
  useLayoutEffect(() => (open ? holdPageUnderWindow({}, read.current()) : undefined), [open]);
}
