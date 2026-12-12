import { useSyncExternalStore } from "react";
import { appleTouchDevice } from "./iosViewport";
import { keepKeyboardUpInTap } from "./keyboardInTap";
import { keyCameLast } from "./lastPress";
import { phoneScreen } from "./screenKind";

// Whether search (⌘K) is open, kept here and not in the product's own state,
// so that opening and closing it redraws the search window alone. Held by the
// product, its press redrew the whole product — the sidebar, the page, its
// bar — on the press's frame: about 165 of the 300–380 ms a 44,000-page
// workspace's search took to show under the NAS condition (2026-11-14).
// What holds back while search is open — ⌘N's menu, ⌘/, the first run's
// steps, a phone's drawer as search closes — reads it here.

let open = false;
const listeners = new Set<() => void>();

export function openSearch() {
  if (!open && !keyCameLast()) keyboardUpTillField();
  setSearchOpen(true);
}

// A phone's search opens with its field focused and the keyboard up, ready
// for the words, as a phone app's search does. Android Chrome raises the
// keyboard for the field focused a frame after the press (overlayLayer's
// typesOnPhone); iPhone Safari only for a field focused in the press itself,
// so a field of its own is focused here, in the press, and the keyboard stays
// up as search's field takes the focus from it (keyboardInTap.ts); it goes
// then, or after a second if nothing took the focus.
function keyboardUpTillField() {
  if (!appleTouchDevice() || !phoneScreen()) return;
  // Its keyboard is the field's: no corrections nor capitals (the field's combobox sets the first two).
  const release = keepKeyboardUpInTap({ autocomplete: "off", autocorrect: "off", autocapitalize: "none", spellcheck: "false" }, true);
  const done = () => { document.removeEventListener("focusin", taken, true); window.clearTimeout(timer); release(); };
  const taken = (event: FocusEvent) => { if (!(event.target instanceof HTMLElement && event.target.dataset.keyboardInTap)) done(); };
  document.addEventListener("focusin", taken, true);
  const timer = window.setTimeout(done, 1000);
}

export function closeSearch() {
  setSearchOpen(false);
}

function setSearchOpen(next: boolean) {
  if (open === next) return;
  open = next;
  for (const listener of [...listeners]) listener();
}

/** Whether search is open now, for a key or a press to ask as it comes. */
export function searchIsOpen() {
  return open;
}

export function subscribeSearchOpen(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/** Whether search is open, drawn again as it opens and closes: for the part that changes with it alone. */
export function useSearchOpen() {
  return useSyncExternalStore(subscribeSearchOpen, searchIsOpen, () => false);
}
