// The one way the keyboard goes back where it was, as what took it — a dialog,
// a menu, the preview, the search box — goes: to the part of the page that had
// it as that was first drawn, before a field of its own took it. A part gone
// meanwhile leaves it to what stood under it: an item of a list to the list
// (files/listKeyboard.ts), one of a menu or a dialog to where those had it from.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { sendList } from "./keys";

export type Place = { part: HTMLElement | null; inList: boolean; under: Place | null };

/** Where each of what is open over the page has the keyboard from, the last opened last. */
const open: Place[] = [];
/** That of the last closed, till it has gone back: what opens in its place has it from there too. */
let leaving: Place | null = null;

export const heldByNone = () => document.activeElement === null || document.activeElement === document.body;

/** Where the keyboard is now, or was: `from`, the part that has just lost it. */
export function placeNow(from: EventTarget | null = document.activeElement): Place {
  const part = from instanceof HTMLElement && from !== document.body ? from : null;
  return { part, inList: Boolean(part?.closest("[data-id], .selection-bar")), under: open[open.length - 1] ?? leaving };
}

/** Takes the keyboard back to a place, unless another part has it. */
export function goBack(place: Place): void {
  // Not past one still open: it keeps the keyboard within itself.
  for (let at: Place | null = place; at && heldByNone() && !open.includes(at); at = at.under) {
    if (at.part?.isConnected) at.part.focus({ preventScroll: true });
    if (heldByNone() && at.inList) sendList("back");
  }
}

/** For what takes the keyboard while it is open: it goes back as it closes — before a dialog under it, which would take it to its first field, looks. */
export function useKeyboardBack(): void {
  const [place] = useState(() => placeNow());
  useLayoutEffect(() => {
    open.push(place);
    return () => {
      open.splice(open.indexOf(place), 1);
      leaving = place;
      window.setTimeout(() => {
        if (leaving === place) leaving = null;
        goBack(place);
      });
    };
  }, [place]);
}

/**
 * For what covers the page: the keyboard, once nothing on the page has it, goes back into it. Only while the page has the
 * keyboard at all: one gone to another window, or to the page this one is framed in, is the person's there, and two pages
 * framed side by side would take it from each other without end. Coming back here, it goes on where it was.
 */
export function useKeyboardHeld(back: () => void): void {
  const latest = useRef(back);
  latest.current = back;
  useEffect(() => {
    let left: EventTarget | null = null;
    const look = (event: FocusEvent) => void window.setTimeout(() => {
      if (!document.hasFocus()) return void (left = event.target);
      const [was, none] = [left, heldByNone()];
      left = null;
      if (none && was instanceof HTMLElement && was.isConnected) was.focus({ preventScroll: true });
      if (heldByNone()) latest.current();
    });
    window.addEventListener("focusout", look);
    window.addEventListener("focus", look);
    return () => {
      window.removeEventListener("focusout", look);
      window.removeEventListener("focus", look);
    };
  }, []);
}

/** useKeyboardBack as a part of what a page draws only while it asks something. */
export function KeyboardBack(): null {
  useKeyboardBack();
  return null;
}
