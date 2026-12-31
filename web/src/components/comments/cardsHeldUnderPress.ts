import { useEffect, useReducer, useRef, type RefObject } from "react";
import { flushSync } from "react-dom";

// A touch's click comes a task or more after the finger lifts, a mouse's with its button.
const TOUCH_CLICK_WAIT_MS = 350;

/**
 * Keeps the cards beside a page's text where they stand while a press on one
 * is under way, so that it ends on what it began on. A press outside the open
 * card closes it as it begins, and a new comment's field is left the same
 * way: the cards under it rose by what it gave up — 41px — and the press let
 * go over the page or another card's ground, a card or a button under it
 * answering nothing, or its card opening in the button's place. They settle
 * as the press ends, before its click is answered, so that a menu it opens
 * stands by its button.
 *
 * Gives the places to draw for those worked out.
 */
export function useCardsHeldUnderPress(column: RefObject<HTMLElement | null>) {
  const drawn = useRef<ReadonlyMap<string, number>>(new Map());
  const held = useRef<ReadonlyMap<string, number> | null>(null);
  const [, settle] = useReducer((turn: number) => turn + 1, 0);
  useEffect(() => {
    let late = 0;
    const letGo = () => {
      window.clearTimeout(late);
      if (!held.current) return;
      held.current = null;
      flushSync(settle);
    };
    const press = (event: PointerEvent) => {
      if (event.button !== 0 || !(event.target instanceof Node) || !column.current?.contains(event.target)) return;
      window.clearTimeout(late);
      held.current = drawn.current;
    };
    // One let go elsewhere may bring no click.
    const lift = (event: PointerEvent) => { if (held.current) late = window.setTimeout(letGo, event.pointerType === "touch" ? TOUCH_CLICK_WAIT_MS : 0); };
    // Before the layers' own, which close on a press as it begins (overlayLayer.ts).
    window.addEventListener("pointerdown", press, true);
    window.addEventListener("pointerup", lift, true);
    window.addEventListener("pointercancel", letGo, true);
    window.addEventListener("click", letGo, true);
    return () => {
      window.clearTimeout(late);
      window.removeEventListener("pointerdown", press, true);
      window.removeEventListener("pointerup", lift, true);
      window.removeEventListener("pointercancel", letGo, true);
      window.removeEventListener("click", letGo, true);
    };
  }, [column]);
  return (tops: ReadonlyMap<string, number>) => {
    drawn.current = held.current ? new Map([...tops, ...held.current]) : tops;
    return drawn.current;
  };
}
