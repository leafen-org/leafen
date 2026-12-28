import { afterNextPaint } from "./afterPress";
import { heldKeptInPlace } from "./heldInPlace";
import { takesTyping } from "./holdTypingAfterPress";
import { dropHeldFromPress, holdTypingFromPress } from "./pageTitleFocus";
import { touchScreen } from "./screenKind";

/** What opens a title or a field to type in as it is pressed says so: a new row's, card's or page's button. */
const TYPES_NEXT = "[data-types-next]";

/**
 * A mouse's press on what opens a title holds what is typed from the moment the button goes down, not from the click it
 * ends in. On a Mac the browser turns to a field a tenth of a second after the focus first comes to one from what is no
 * text: a letter an input method would make by then is made nowhere, however idle the page (2026-12-27, measured in a page
 * of one button and one field: lost up to 96 ms after, whole from 101 ms). A press lasts about as long. With text being
 * written already there is no such wait, and it keeps the focus till the click. Let go with nothing opened — the pointer
 * gone off it — the button has the focus, as a press gives it.
 */
export function watchPressesThatTypeNext() {
  if (typeof document === "undefined") return;
  let mouse = false;
  document.addEventListener("pointerdown", (event) => { mouse = event.pointerType === "mouse"; }, { capture: true, passive: true });
  document.addEventListener("mousedown", (event) => {
    const control = event.target instanceof Element ? event.target.closest<HTMLElement>(TYPES_NEXT) : null;
    if (!control || !mouse || event.button !== 0 || touchScreen() || control.matches(":disabled") || takesTyping(document.activeElement)) return;
    // The focus goes to the field that holds the typing alone, not to the button first (keepFocusAtPress).
    event.preventDefault();
    holdTypingFromPress();
    window.addEventListener("mouseup", () => {
      // The click's own work is done by then, and what it opens drawn.
      window.setTimeout(() => afterNextPaint(() => {
        if (heldKeptInPlace() || !dropHeldFromPress()) return;
        if (control.isConnected && document.activeElement === document.body) control.focus({ preventScroll: true, focusVisible: false } as FocusOptions);
      }));
    }, { capture: true, once: true });
  }, true);
}
