import type { RefObject } from "react";

/**
 * A layer's `onCaretKeyDown` for one that stays open once the text under it
 * has the caret back (a color list, a link window): Escape there closes it
 * alone, before the text, or the peek the text is in, takes the key. Escape
 * inside it is its own `onEscape`'s.
 */
export function closesFromCaret(ref: RefObject<HTMLElement | null>, close: () => void) {
  return (event: KeyboardEvent) => {
    if (event.key !== "Escape" || (event.target instanceof Node && ref.current?.contains(event.target))) return;
    event.preventDefault(); event.stopPropagation(); close();
  };
}
