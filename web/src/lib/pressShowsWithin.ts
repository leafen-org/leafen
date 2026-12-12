import { type RefObject, useEffect, useRef } from "react";

/**
 * Runs `attach` on the element `ref` points at while `on`, undone by what it
 * returns — and moves it to another element the ref comes to point at as the
 * component draws again: a row first drawn without that element (a database's
 * one view keeping its tools in its title row, a tabs block with no tab yet)
 * has it once a second view or a first tab is made, and it answers then
 * without the page being loaded again.
 */
function useOnElement(ref: RefObject<HTMLElement | null>, on: boolean, attach: (element: HTMLElement) => () => void) {
  const held = useRef<{ element: HTMLElement; detach(): void } | null>(null);
  useEffect(() => {
    const element = on ? ref.current : null;
    if (held.current?.element === element) return;
    held.current?.detach();
    held.current = element ? { element, detach: attach(element) } : null;
  });
  useEffect(() => () => {
    held.current?.detach();
    held.current = null;
  }, []);
}

/**
 * On a touch screen, what a pointer over `ref` brings out on a desktop, a
 * press in it brings out, as a tap that lands there shows a hovered part:
 * the element carries `data-pressed-within` from a press
 * inside it until a press lands elsewhere, a press on a window or menu
 * drawn over the page (its tab's menu, say) leaving it as it is. The mark is
 * set on the element itself, so nothing is drawn again for it.
 */
export function usePressShowsWithin(ref: RefObject<HTMLElement | null>, on: boolean) {
  useOnElement(ref, on, (element) => {
    const pressed = (event: PointerEvent) => {
      const target = event.target instanceof Element ? event.target : null;
      if (element.contains(target)) element.setAttribute("data-pressed-within", "");
      else if (!target?.closest("[data-overlay-root]")) element.removeAttribute("data-pressed-within");
    };
    document.addEventListener("pointerdown", pressed, true);
    return () => {
      document.removeEventListener("pointerdown", pressed, true);
      element.removeAttribute("data-pressed-within");
    };
  });
}

const KEYS = "data-keys-since-pointer";
const keyed = new Set<HTMLElement>();
let keysSincePointer = false, listening = false;

function keysLead(on: boolean) {
  if (keysSincePointer === on) return;
  keysSincePointer = on;
  for (const element of keyed) element.toggleAttribute(KEYS, on);
}

/**
 * What a pointer over `ref` brings out, the keys bring out too: `ref`
 * carries `data-keys-since-pointer` from any key put down — a letter typed
 * anywhere, Shift alone, Delete taking a chosen tab away, Escape letting a
 * block go — until the hand next moves the pointer (not the moves a browser
 * makes up as the page changes under a still one), as a tab row's "+" shows
 * in every tabs block while the keys are in use. The mark is set on the
 * element itself, so nothing is drawn again for it. A touch screen has no
 * pointer to move: there it does nothing.
 */
export function useKeysShowWithin(ref: RefObject<HTMLElement | null>, on: boolean) {
  useOnElement(ref, on, (element) => {
    if (!listening) {
      listening = true;
      document.addEventListener("keydown", () => keysLead(true), true);
      document.addEventListener("pointermove", (event) => {
        if (event.pointerType !== "touch" && (event.movementX || event.movementY)) keysLead(false);
      }, { capture: true, passive: true });
    }
    keyed.add(element);
    element.toggleAttribute(KEYS, keysSincePointer);
    return () => {
      keyed.delete(element);
      element.removeAttribute(KEYS);
    };
  });
}

const WITHIN = "data-pointer-within";

/**
 * What a pointer over `ref` brings out, kept until the pointer goes out of it
 * onto the page, as the view tabs keep their "+": `ref` carries
 * `data-pointer-within` from the pointer's
 * coming over it until it goes from it to something else on the page or out
 * of the window. Gone from it into a menu or window drawn over the page (its
 * "+"'s, a tab's, with their shade), it keeps it there and after they close
 * wherever the pointer then is — a view made from the "+", its settings
 * open; a view deleted from its tab's menu — until it comes over `ref` again
 * and goes out. A touch's press does neither (usePressShowsWithin).
 */
export function usePointerStaysWithin(ref: RefObject<HTMLElement | null>, on: boolean) {
  useOnElement(ref, on, (element) => {
    const over = (event: PointerEvent) => {
      if (event.pointerType !== "touch") element.setAttribute(WITHIN, "");
    };
    const out = (event: PointerEvent) => {
      const to = event.relatedTarget instanceof Element ? event.relatedTarget : null;
      if (event.pointerType === "touch" || to && (element.contains(to) || to.closest("[data-overlay-root]"))) return;
      element.removeAttribute(WITHIN);
    };
    element.addEventListener("pointerover", over);
    element.addEventListener("pointerout", out);
    return () => {
      element.removeEventListener("pointerover", over);
      element.removeEventListener("pointerout", out);
      element.removeAttribute(WITHIN);
    };
  });
}
