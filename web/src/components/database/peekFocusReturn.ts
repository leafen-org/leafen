import type { RefObject } from "react";
import { caretOnceAnswered } from "@/components/editor/focus";
import { actedSince } from "@/lib/actedSince";
import { takesTyping } from "@/lib/holdTypingAfterPress";
import { keyCameLast, keysLedFocus } from "@/lib/lastPress";
import { holdingTyping } from "@/lib/pageTitleFocus";
import { shutBehindModal } from "@/lib/modalFocus";
import { touchScreen } from "@/lib/screenKind";

// When each peek's panel began taking its focus: its opening, or a caret
// asked of its title. That focus comes a frame or more on, and what the
// person did in the meantime is theirs (actedSince.ts).
const focusAskedAt = new WeakMap<Element, number>();
function actedSinceFocusAsked(panel: Element) {
  const asked = focusAskedAt.get(panel);
  return asked !== undefined && actedSince(asked);
}

/**
 * Takes a row peek's focus as it opens, for its closing (DatabaseRowPage):
 * the focus goes back where a key left it, and only while it has nowhere else
 * to be — on the page itself, or still in the peek. A peek a press opened
 * closes to nothing chosen: text being written shows its focus with no key
 * behind it, and what a press beside the peek took — a cell's field, a line of
 * the page — keeps it. A field to write in a key opened the peek from gets
 * none back either: the focus is on nothing, as after the relation
 * picker's Enter opened a linked page over it, so the letter goes to no
 * search.
 */
export function peekFocusReturn(panel: RefObject<HTMLElement | null>): () => void {
  if (panel.current) focusAskedAt.set(panel.current, performance.now());
  const active = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  const back = keyCameLast() && keysLedFocus(active) && !takesTyping(active) ? active : null;
  return () => {
    const peek = panel.current;
    window.requestAnimationFrame(() => {
      const now = document.activeElement;
      const lost = !now || now === document.body || !now.isConnected || Boolean(peek?.contains(now));
      if (back?.isConnected && lost) back.focus();
    });
  };
}

/**
 * Whether a field of an opening peek — its title, its body — already has the
 * focus, which it keeps. A modal layer gives a center peek's first button the
 * focus as it opens (overlayLayer.ts), which wore its ring when the peek was
 * opened by its address; it opens on its title, or itself, with no
 * ring: the peek takes that from the button. So does a peek the person
 * pressed, typed or pasted in after it began opening (blocks pasted in
 * chosen, no field focused): its opening leaves the focus where they did.
 */
export function peekFieldFocused(panel: HTMLElement | null): boolean {
  return Boolean(panel && actedSinceFocusAsked(panel)) || peekFieldHasFocus(panel);
}

/** Whether a field of a peek — its title, its body — has the focus now. */
export function peekFieldHasFocus(panel: HTMLElement | null): boolean {
  const active = document.activeElement;
  return Boolean(panel && active && active !== panel && panel.contains(active)
    && active.closest("[contenteditable='true'], input, textarea, select"));
}

/**
 * Whether a page or row opening — a peek, a row's page opened full, a page
 * peek, a page (emptyPageTitleCaret.ts) — puts the caret in its title of
 * itself. A touch screen's leaves the focus on the page, no keyboard rising,
 * but for an untitled page; a row or page just made still asks for its title
 * (pageTitleFocus), as "+ 새 페이지" puts the caret in the new row's
 * empty title there.
 */
export function openingTakesTitleCaret(): boolean {
  return !touchScreen();
}

/**
 * Whether a peek opening now gives its title the caret (caretAtPeekTitle):
 * side or center, opened from the page or by the tab's address.
 */
export function peekTitleTakesCaret(): boolean {
  return openingTakesTitleCaret();
}

// How long an opening peek's title is waited for.
const TITLE_WAIT_MS = 3000;
// The title of a peek's page or row, before anything else of it.
export const PEEK_TITLE = "[data-row-page-title], [data-page-title-editor='true']";

/**
 * Puts the caret at the end of an opening peek's title. The title can come a
 * few frames after the peek (`wait`: no sooner than the next), editable once
 * the page has loaded; what is typed meanwhile waits for it and is typed
 * there (caretOnceAnswered: a letter typed while it loaded made the caret
 * give up, and went nowhere). A field of it, or anything outside
 * it, the reader focuses first, or a press meanwhile, keeps it. Turned
 * between side and center by its view options, it takes the caret there
 * again; `panel` is then read as it is drawn. Returns what stops the wait.
 */
export function caretAtPeekTitle(panel: HTMLElement | null | (() => HTMLElement | null), title: string, wait = false): () => void {
  const peek = () => (typeof panel === "function" ? panel() : panel);
  const opening = peek();
  if (!opening || !peekTitleTakesCaret()) return () => undefined;
  let frame = 0;
  const started = performance.now();
  focusAskedAt.set(opening, started);
  const land = caretOnceAnswered(peek);
  const place = () => {
    const shown = peek(), active = document.activeElement;
    if (!shown?.isConnected) { land(null); return; }
    if (peekFieldHasFocus(shown) || (active && active !== document.body && !shown.contains(active) && !holdingTyping())) { land("kept"); return; }
    const element = shown.querySelector<HTMLElement>(title);
    if (element?.isContentEditable && !shutBehindModal(element)) land({ field: element, position: "end" });
    else if (performance.now() - started < TITLE_WAIT_MS) frame = window.requestAnimationFrame(place);
    else land(null);
  };
  if (wait) frame = window.requestAnimationFrame(place); else place();
  return () => { window.cancelAnimationFrame(frame); land(null); };
}
