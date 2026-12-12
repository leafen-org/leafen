import { bringLineOver, caretLineBottom, pageScrollOf } from "./phoneLineInSight";
import { PHONE_TOOLS_FOOT_GAP } from "./phoneTools";
import { phoneScreen } from "./screenKind";
import { keyboardShortening, softKeyboardShown } from "./softKeyboard";

// A comment's box in a phone's page — a thread's reply box, the field for a
// new discussion under a title or a database page's properties — has its
// tools on a line under its words (CommentReplyComposer.module.css), and the
// box is what stays in sight over the soft keyboard while it is written in,
// not only its caret's line: the browser brings the field into sight, the
// tools under it stayed under the keyboard's edge, and a reply sent there
// moved the box lower still (2026-11-29, Android Chrome at 411: the send
// 446–472 of a window 470 tall, then 471–497, under the keyboard). The page's own scroll brings it up, as it
// does a page's line over its tools (phoneLineInSight.ts); a box in a sheet
// or a window is placed by what holds it. The window put back after iPhone
// Safari rolled it (phoneWindowHold.ts) brings the same up, not the caret's
// line alone: that left the tools under the keyboard's edge, where Safari's
// floating address stands (2026-11-29, the iOS simulator at 402 with the
// window rolled by a script: the send 443–469 of the screen, what shows
// ending at 446).
//
// As the keyboard comes for a box tapped or opened on a phone, the line
// written in goes to the middle of what shows, so the person sees what they
// write with the page around it: in iPhone Safari any box below the middle
// (as far as the page goes), and a box the keyboard would cover in Android
// Chrome, which leaves one shown above it where it is.

const BOX = "[data-comment-reply-box], [data-comments-composer]";
const FIELD = "[data-comment-field]";
const HELD_ELSEWHERE = '[role="dialog"], [data-phone-sheet], [data-phone-window]';

function boxOf(field: Element | null): HTMLElement | null {
  if (!(field instanceof HTMLElement) || !field.closest(FIELD) || field.closest(HELD_ELSEWHERE)) return null;
  return field.closest<HTMLElement>(BOX);
}

/**
 * What of the field written in stays in sight over the foot of what shows: a
 * comment's box with its tools — a box taller than the room keeps its caret's
 * line in sight instead (`top`) — and any other field its caret's line.
 */
export function writtenFoot(field: HTMLElement): { element: HTMLElement; bottom: number; top?: number } {
  const box = boxOf(field);
  const caret = caretLineBottom(field);
  return box ? { element: box, bottom: box.getBoundingClientRect().bottom, top: caret - 24 } : { element: field, bottom: caret };
}

// The line written in brought to the middle of what shows as the keyboard
// comes, `bottomBefore` its box's foot before that (screen place).
function bringToMiddle(field: HTMLElement, bottomBefore: number) {
  const height = window.visualViewport?.height ?? window.innerHeight;
  // iPhone Safari's keyboard lays over the window; Android Chrome's shortens it.
  const laidOver = keyboardShortening() === 0;
  const scroller = laidOver || bottomBefore > height ? pageScrollOf(field) : null;
  if (!scroller) return;
  const bottom = caretLineBottom(field);
  const top = Math.max(field.getBoundingClientRect().top, bottom - 24);
  // Counted with the window where it is put back to (phoneWindowHold.ts), not where Safari rolled it.
  const by = (top + bottom) / 2 + window.scrollY - height / 2;
  if (by > 0 || !laidOver) scroller.scrollTop += by;
}

/** Starts keeping a phone page's comment box, its tools with it, over the soft keyboard while it is written in. */
export function watchCommentBoxInSight() {
  if (typeof window === "undefined" || !window.matchMedia?.("(pointer: coarse)")?.matches) return;
  let frame = 0;
  let watched: HTMLElement | null = null;
  // The box about to take a keyboard, as it stood with none up.
  let rest: { box: HTMLElement; bottom: number } | null = null;
  const noteRest = (event: Event) => {
    const box = softKeyboardShown() || !(event.target instanceof Element) ? null : boxOf(event.target);
    if (box) rest = { box, bottom: box.getBoundingClientRect().bottom };
  };
  const resized = new ResizeObserver(() => later());
  const place = () => {
    const box = boxOf(document.activeElement);
    if (box !== watched) {
      resized.disconnect();
      watched = box;
      // The box grows as it is written in; its thread as a reply sent from it shows over it.
      const thread = box?.closest("[data-comment-thread]");
      if (box) resized.observe(box);
      if (thread) resized.observe(thread);
    }
    if (!box || !softKeyboardShown()) return;
    if (rest?.box === box && phoneScreen()) bringToMiddle(document.activeElement as HTMLElement, rest.bottom);
    rest = null;
    const viewport = window.visualViewport;
    const foot = viewport ? viewport.offsetTop + viewport.height : window.innerHeight;
    const { element, bottom, top } = writtenFoot(document.activeElement as HTMLElement);
    bringLineOver(element, bottom, foot, { gap: PHONE_TOOLS_FOOT_GAP, top });
  };
  // After the browser's own bringing into sight, and after what moved the box (a reply sent above it) is drawn.
  const later = () => {
    window.cancelAnimationFrame(frame);
    frame = window.requestAnimationFrame(place);
  };
  document.addEventListener("touchstart", noteRest, { capture: true, passive: true });
  document.addEventListener("focusin", noteRest);
  document.addEventListener("focusin", later);
  document.addEventListener("focusout", later);
  window.visualViewport?.addEventListener("resize", later);
  window.addEventListener("resize", later);
}
