import { useCallback, useEffect, useRef, useState, type KeyboardEvent as KeyPress, type MouseEvent, type PointerEvent } from "react";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { layerOpenOver, onLayersChanged } from "@/lib/overlayLayer";
import { fieldFocusOnOpen } from "@/lib/screenKind";

/**
 * The start screen's search holds the keys' focus while the screen rests, so
 * what is typed goes into it without a press on it first, a Korean word's
 * first letter too: the input method starts its composition in the field
 * that has the focus as the key comes, and a focus moved there after the key
 * would lose that letter. So the field takes the focus as the screen opens,
 * and again once what was open over it closes or the focus fell to nothing;
 * a press of the mouse anywhere on the screen leaves the focus in it, the
 * press itself doing what it does. Keys that go from place to place light
 * the place they come to, the focus staying in the field (StartScreen.tsx).
 * Not on a touch screen, where a focused field raises the keyboard: there the
 * field waits for a tap.
 *
 * The field rests as quietly as the screen: it is drawn as in use — its
 * ring, its caret — once something is typed, or it was pressed, or the Tab
 * key came to it, and not for the focus the screen gave it or a menu gave
 * back.
 */
export function useStartField() {
  const field = useRef<HTMLInputElement>(null);
  const [awake, setAwake] = useState(false);
  const [held, setHeld] = useState(false);
  // The Tab key is moving the focus now.
  const tabbing = useRef(false);
  // The window lost the focus with the field's: its tab or app left for another.
  const left = useRef(false);
  const pointer = useRef("");

  /** Whether the field may take the focus: nothing has it, and nothing is open over the field. */
  const free = useCallback(() => {
    const input = field.current;
    if (!input?.isConnected || layerOpenOver(input)) return false;
    const now = document.activeElement;
    return !now || now === document.body || now === document.documentElement;
  }, []);

  useEffect(() => {
    if (!fieldFocusOnOpen()) return undefined;
    // As the screen opens, at once.
    if (free()) field.current?.focus({ preventScroll: true });
    // As what was over it closes, or the focus falls to nothing, once that is painted: a menu's or window's own giving
    // back comes first, and a window opened meanwhile keeps it.
    let cancel = () => {};
    const soon = () => {
      cancel();
      cancel = giveFocusBack({ to: () => field.current, when: free, keepScroll: true, unlessOpened: true });
    };
    const off = onLayersChanged(soon);
    const tab = (event: KeyboardEvent) => {
      if (event.key !== "Tab") return;
      tabbing.current = true;
      window.setTimeout(() => { tabbing.current = false; });
    };
    document.addEventListener("keydown", tab, true);
    // A control that took the focus and went (a menu's row, a closed window's button) leaves it to nothing.
    const lost = (event: FocusEvent) => { if (!event.relatedTarget) soon(); };
    document.addEventListener("focusout", lost);
    return () => {
      cancel();
      off();
      document.removeEventListener("focusout", lost);
      document.removeEventListener("keydown", tab, true);
    };
  }, [free]);

  return {
    field,
    /** The field has the focus. */
    held,
    awake,
    /** What the field is told as it takes and loses the focus, and as it is pressed. */
    fieldProps: {
      onFocus: () => {
        setHeld(true);
        // Back in the window it was left in, it is as it was; given back by a menu or window that closed, as it rests.
        if (!left.current) setAwake(tabbing.current);
        left.current = false;
      },
      onBlur: () => {
        setHeld(false);
        left.current = document.activeElement === field.current;
        if (!left.current) setAwake(false);
      },
      onPointerDown: () => setAwake(true),
    },
    /** What the screen around the field is told of presses: a mouse's leaves the focus in the field. */
    roomProps: {
      onPointerDown: (event: PointerEvent<HTMLElement>) => { pointer.current = event.pointerType; },
      onMouseDown: (event: MouseEvent<HTMLElement>) => {
        const input = field.current;
        // Its main button or the one that opens a menu; not a finger's, nor one in what is drawn over the screen from inside it (a menu of its foot's), nor the field's own.
        if (!input || pointer.current !== "mouse" || (event.button !== 0 && event.button !== 2) || !fieldFocusOnOpen()
          || !(event.target instanceof Node) || !event.currentTarget.contains(event.target) || input.closest("label")?.contains(event.target)) return;
        event.preventDefault();
        if (document.activeElement !== input) input.focus({ preventScroll: true });
      },
      // A letter typed with the keys' focus on a control of the screen (put there by a screen reader, or the Tab key on
      // the foot's line) goes to the search, as the field would have taken it.
      onKeyDown: (event: KeyPress<HTMLElement>) => {
        const input = field.current;
        if (!input || event.target === input || event.ctrlKey || event.metaKey || event.altKey
          || !(event.target instanceof Node) || !event.currentTarget.contains(event.target)
          || !((event.key.length === 1 && event.key !== " ") || imeComposing(event))) return;
        input.focus({ preventScroll: true });
      },
    },
    /** What a menu or window opened now gives the focus back to as it closes: the field where it had it, else `control`. */
    backTo: (control: HTMLElement | null) => (field.current && document.activeElement === field.current ? field.current : control),
  };
}
