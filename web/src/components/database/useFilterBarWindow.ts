import { useEffect, useRef, useState, type RefObject } from "react";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { keyCameLast, keysLedToLastPress } from "@/lib/lastPress";

/** What of a view's filter bar is open: a filter's editor, named by its property and its place among that property's, or one of the bar's own windows. */
export type FilterBarWindow = "add" | "sort" | "advanced" | "save" | `pill:${string}`;

export const pillWindow = (propertyId: string, nth = 0): FilterBarWindow => `pill:${propertyId}${nth ? `:${nth}` : ""}`;

/**
 * Ends an open window with the pill it hangs from — reset, removed, taken off by someone else, or its bar folded — so
 * that a filter or sort saved later, by anyone, shows its pill alone. A pill just added is waited for: a view that is
 * still taking it in has never shown it.
 */
export function useEndsWithItsPill(open: string | null, there: boolean, close: () => void) {
  const shown = useRef<string | null>(null);
  useEffect(() => {
    if (open !== null && there) { shown.current = open; return; }
    const went = open !== null && shown.current === open;
    shown.current = null;
    if (went) close();
  });
}

/**
 * The filter bar's one open window. One the toolbar's "필터" or "정렬" opened here (a pill's editor, the sorts, the
 * sorts' pill pressed) belongs to that button as well: with the focus left on it, Escape closes the window; and as the
 * window closes the button takes the focus back where it has no place left — the page or view holding the bar,
 * focused by the press, is no place. The advanced filter's window does neither: Escape never closes it.
 */
export function useFilterBarWindow(barRef: RefObject<HTMLElement | null>, there: (window: FilterBarWindow) => boolean) {
  const [open, setOpen] = useState<FilterBarWindow | null>(null);
  const openedFrom = useRef<{ open: FilterBarWindow; from: HTMLElement | null } | null>(null);
  useEndsWithItsPill(open, open !== null && there(open), () => setOpen(null));
  useEffect(() => {
    const opened = openedFrom.current;
    if (!opened || open === opened.open) return;
    openedFrom.current = null; const from = opened.from;
    if (open !== null || !from || opened.open === "advanced") return;
    return giveFocusBack({ to: from, keepScroll: true, unlessOpened: true, ring: () => keyCameLast() || keysLedToLastPress(), when: () => {
      const active = document.activeElement, bar = barRef.current, holder = !!active && active !== from && !!bar && active.contains(bar);
      // The sorts' pill a press opened them from keeps no place either.
      return !active || active === document.body || !active.isConnected || holder || opened.open === "sort" && active.matches("[data-quick-sort]");
    } });
  }, [barRef, open]);
  return {
    open, setOpen,
    openFrom: (window: FilterBarWindow, from?: HTMLElement | null) => { setOpen(window); openedFrom.current = { open: window, from: from ?? null }; },
    /** The toolbar's button the window open now came from, one with it. */
    opener: () => openedFrom.current && openedFrom.current.open !== "advanced" ? openedFrom.current.from : null,
  };
}
