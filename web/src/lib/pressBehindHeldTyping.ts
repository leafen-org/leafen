import { afterNextPaint } from "./afterPress";
import { giveHeldInPlace, heldKeptInPlace } from "./heldInPlace";
import { heldTypingPlaying, heldTypingReadying } from "./heldTypingPlayback";
import { holdingTyping, holdingTypingForAnotherPage, holdsNothingYet } from "./pageTitleFocus";

/**
 * A press made while words typed before it are still on their way to a place
 * that is opening — held for a new comment's box, a line or a field still
 * coming, or waiting for that place's caret — comes after them, as a key typed
 * after them does: it reaches nothing on the page until they are in their
 * place, and is then made again where it was made. Let through at once, it
 * took the caret from the place they were for, and they went nowhere: a new
 * comment's box drawn but not given the caret yet closed as an empty one, and
 * a press under the page's lines began a hold of its own over what was held
 * (words typed right after ⌘⇧M, then Enter and a press under the lines, about
 * one time in four with nothing else running). A press while they play puts
 * them in at once instead (playHeldTyping); with nothing typed yet, a press
 * goes on at once to take the caret where it was made.
 */
export function watchPressesBehindHeldTyping() {
  if (typeof window === "undefined") return;
  // Capture on the window, ahead of everything the page listens with: no part of the press reaches it.
  window.addEventListener("pointerdown", (event) => {
    // What is typed in its title's place is the title's before the press goes on; one on those words themselves was made
    // on what held them, gone by now, and puts the title's caret there.
    const onWords = heldKeptInPlace() && event.target instanceof HTMLTextAreaElement && event.target.dataset.newPageTypingHold !== undefined;
    giveHeldInPlace();
    if (!event.isTrusted || event.button !== 0 || !(onWords || waiting.length || wordsOnTheirWay())) return;
    stop(event);
    const { clientX: x, clientY: y, pointerId, shiftKey, metaKey, ctrlKey, altKey } = event;
    if (onWords) caretToPoint(x, y);
    const target = !onWords && event.target instanceof Element ? event.target : null, box = target?.getBoundingClientRect();
    // Where it was made, kept by what it was made on — the place in its text, the point on it — as what the words set off may
    // move it (a new comment sent makes room beside the page's text for its card).
    const caret = target && fieldOf(target)?.isContentEditable ? caretRangeAt(x, y) : null;
    waiting.push({ target, at: { x: x - (box?.left ?? 0), y: y - (box?.top ?? 0) }, caret, pointerId,
      keys: { shiftKey, metaKey, ctrlKey, altKey }, up: false });
    if (waiting.length === 1) afterWordsPlaced();
  }, true);
  window.addEventListener("pointerup", (event) => {
    const press = waiting.find((one) => one.pointerId === event.pointerId && !one.up);
    if (!event.isTrusted || !press) return;
    stop(event);
    press.up = true;
    // Its mouse events and its click come in this same turn.
    clicking = true;
    window.setTimeout(() => { clicking = false; pressAgain(); }, 0);
  }, true);
  window.addEventListener("pointercancel", (event) => {
    if (event.isTrusted) waiting = waiting.filter((one) => one.pointerId !== event.pointerId || one.up);
  }, true);
  for (const type of ["mousedown", "mouseup", "click", "dblclick"]) {
    window.addEventListener(type, (event) => { if (event.isTrusted && (clicking || waiting.some((one) => !one.up))) stop(event); }, true);
  }
}

type WaitingPress = {
  target: Element | null; at: { x: number; y: number }; caret: Range | null; pointerId: number; keys: EventModifierInit; up: boolean;
};

// Presses made while words were on their way, in the order made; whether the words are in their place now; whether a
// held press's own mouse events and click are still to come.
let waiting: WaitingPress[] = [];
let placed = false;
let clicking = false;

function stop(event: Event) {
  event.preventDefault();
  event.stopImmediatePropagation();
}

/** Whether words typed are on their way to a place in the page shown, not played yet: held in the field holding them, or waiting for the place's caret. */
function wordsOnTheirWay() {
  if (heldTypingPlaying()) return false;
  if (heldTypingReadying()) return true;
  const active = document.activeElement;
  return active instanceof HTMLTextAreaElement && active.dataset.newPageTypingHold !== undefined && holdingTyping()
    && !holdingTypingForAnotherPage() && !holdsNothingYet(active);
}

/**
 * Waits for the words to be in their place — no longer in the field holding
 * them, nor waiting for the place's caret, nor being played — and the frame
 * after them painted, the page standing as they left it (a comment sent, its
 * card closed). Read by what holds them, not by where the focus is: a browser
 * that moves the focus at a held press leaves them on their way all the same,
 * the place taking them as it opens.
 */
function afterWordsPlaced() {
  const hold = document.querySelector<HTMLTextAreaElement>("textarea[data-new-page-typing-hold]");
  const holds = hold !== null && (hold.value !== "" || (document.activeElement === hold && !holdsNothingYet(hold)));
  if (heldTypingPlaying() || heldTypingReadying() || holds) { window.setTimeout(afterWordsPlaced, 16); return; }
  afterNextPaint(() => { placed = true; pressAgain(); });
}

/**
 * The presses held, made again once the words are in their place and each has
 * been let go: in text, the caret where it was pressed, by the editor's own
 * selection; on anything else, the press itself, which what it lands on
 * answers as it answers a press there.
 */
function pressAgain() {
  if (!placed || clicking) return;
  while (waiting.length && waiting[0].up) {
    const { target, at, caret, keys } = waiting.shift()!;
    if (!target?.isConnected) continue;
    const box = target.getBoundingClientRect(), x = box.left + at.x, y = box.top + at.y;
    const text = fieldOf(target);
    if (text?.isContentEditable) {
      // The editor is drawn already, its code loaded.
      void Promise.all([import("@/components/editor/nativeTiptapFocus"), import("@/components/editor/caretBesideLine")])
        .then(([{ placeNativeTiptapCaretAt }, { caretBesideLine }]) => {
          if (!(caret?.startContainer.isConnected && placeNativeTiptapCaretAt(text, caret.startContainer, caret.startOffset))) caretBesideLine(text, { x, y });
        });
      continue;
    }
    if (text instanceof HTMLInputElement || text instanceof HTMLTextAreaElement) { text.focus(); continue; }
    const init = { bubbles: true, cancelable: true, composed: true, clientX: x, clientY: y, button: 0, ...keys };
    target.dispatchEvent(new PointerEvent("pointerdown", { ...init, pointerId: 1, pointerType: "mouse", isPrimary: true, buttons: 1 }));
    target.dispatchEvent(new MouseEvent("mousedown", { ...init, buttons: 1 }));
    target.dispatchEvent(new PointerEvent("pointerup", { ...init, pointerId: 1, pointerType: "mouse", isPrimary: true }));
    target.dispatchEvent(new MouseEvent("mouseup", init));
    target.dispatchEvent(new MouseEvent("click", init));
  }
  if (!waiting.length) placed = false;
}

// The field a press landed in: text being written, not a block drawn in it that takes no typing (a database, a
// picture), which takes the press itself.
const fieldOf = (target: Element) => target.closest<HTMLElement>("[contenteditable], input, textarea");

/** Puts the caret of the field that has the focus where a point on screen falls in its words. */
function caretToPoint(x: number, y: number) {
  const field = document.activeElement, caret = caretRangeAt(x, y);
  if (!caret) return;
  if (field instanceof HTMLInputElement) { if (caret.startContainer === field) field.setSelectionRange(caret.startOffset, caret.startOffset); }
  else if (field?.contains(caret.startContainer)) document.getSelection()?.collapse(caret.startContainer, caret.startOffset);
}

/** The collapsed range a point on screen falls in, by the browser's own caret placement. */
function caretRangeAt(x: number, y: number): Range | null {
  const position = (document as Document & { caretPositionFromPoint?: (x: number, y: number) => { offsetNode: Node; offset: number } | null })
    .caretPositionFromPoint?.(x, y);
  if (!position) return document.caretRangeFromPoint?.(x, y) ?? null;
  const range = document.createRange();
  range.setStart(position.offsetNode, position.offset);
  return range;
}
