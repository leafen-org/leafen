// The keyboard while a dialog is over the page: it goes into the dialog —
// to the first field it asks in, the button that answers it (its main one, or
// the red one of a question whose answer takes something away), or the dialog itself —,
// goes round within it, and goes back where it was as the dialog closes
// (shell/keyboardPlace.ts). A button or a tab it opens on shows a ring, opened
// with the pointer too (a11y.css): Enter would press it. And the name a screen
// reader gives the dialog: its title's words, those marked `data-dialog-name`
// where a button stands beside them.
import { useEffect, useId, useRef, type KeyboardEvent } from "react";
import { useKeyboardBack, useKeyboardHeld } from "../shell/keyboardPlace";

const FIELD = ".dialog-title input, .dialog-body input:not([type=checkbox], [type=radio], [type=hidden]), .dialog > input, .dialog textarea, .share-window input:not([type=checkbox], [type=radio], [type=hidden])";

/** Puts the keyboard on what a window opens on, and marks it as that; a field shows its own caret and frame. */
export function openOn(stop: HTMLElement): void {
  if (!(stop instanceof HTMLInputElement || stop instanceof HTMLTextAreaElement)) stop.dataset.openedOn = "";
  stop.focus({ preventScroll: true });
}

/** `from`: what takes the keyboard as the dialog opens in place of all that, by its selector; the dialog itself where it is "". */
export function useDialogKeyboard(from?: string) {
  const box = useRef<HTMLDivElement>(null);
  const name = useId();
  useKeyboardBack();
  const come = (opening: boolean) => {
    const at = box.current;
    if (!at) return;
    const first = [...at.querySelectorAll<HTMLElement>(FIELD)].find((field) => field.offsetParent !== null && !(field as HTMLInputElement).disabled);
    if (opening && from !== undefined) {
      const named = from ? at.querySelector<HTMLElement>(from) : null;
      return (named ?? at).focus({ preventScroll: true, focusVisible: named !== null } as FocusOptions);
    }
    const main = opening ? (at.querySelector<HTMLElement>(".dialog-actions .primary:not([disabled])") ?? at.querySelector<HTMLElement>(".dialog-actions .pill-button.danger:not([disabled])")) : null;
    if (opening && (first ?? main)) openOn((first ?? main)!);
    else (first ?? at).focus({ preventScroll: true });
  };
  useEffect(() => {
    const now = document.activeElement;
    if (!box.current?.contains(now)) come(true);
    else if (now instanceof HTMLElement && now !== box.current) openOn(now);
  }, []);
  // What had the keyboard may go, as the dialog shows another of its pages:
  // not to the main button then, which a key held a moment longer would press.
  useKeyboardHeld(() => !document.querySelector(".menu-layer") && come(false));
  useEffect(() => {
    const title = box.current?.querySelector("[data-dialog-name]") ?? box.current?.querySelector(".dialog-title");
    if (title && !title.id) title.id = name;
  });
  // The Enter that opened it, still held, answers nothing: it repeats onto the button that has the keyboard, which may delete for good.
  const held = useRef(true);
  const onKeyDownCapture = (event: KeyboardEvent) => {
    if (!event.repeat) held.current = false;
    else if (held.current && event.key === "Enter") (event.preventDefault(), event.stopPropagation());
  };
  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key !== "Tab" || !box.current) return;
    const stops = [...box.current.querySelectorAll<HTMLElement>("a[href], button:not([disabled]), input:not([disabled]), select, textarea, [tabindex='0']")].filter(
      (stop) => stop.tabIndex >= 0 && stop.offsetParent !== null,
    );
    const now = document.activeElement;
    const edge = event.shiftKey ? stops[0] : stops[stops.length - 1];
    if (!stops.length || (now !== edge && !(now === box.current && event.shiftKey))) return;
    event.preventDefault();
    (event.shiftKey ? stops[stops.length - 1] : stops[0]).focus();
  };
  return { ref: box, role: "dialog", "aria-modal": true, "aria-labelledby": name, tabIndex: -1, onKeyDown, onKeyDownCapture } as const;
}
