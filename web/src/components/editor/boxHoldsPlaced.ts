import { useLayoutEffect, type RefObject } from "react";

/**
 * A text line's row and frame are boxes of their own (positioned) only while
 * they hold something placed against them: the row its handles and "💬+"
 * drawn, a handle awake, its marks; the frame its wash while chosen or
 * flashed. A text line's row, its words and a nested line's frame were three
 * positioned boxes a line, 90,000 on a page of 30,000 lines, which the
 * browser went through at each pointer test and each frame; a line the
 * pointer never came to now holds none. The rules that make them boxes are
 * EditorBlocks.module.css' (data-places), set here before the frame that
 * shows what they hold.
 */

const holding = new WeakMap<HTMLElement, number>();

export function useHoldsPlaced(box: RefObject<HTMLElement | null>, held: boolean) {
  useLayoutEffect(() => {
    const element = box.current;
    if (!held || !element) return;
    const count = (holding.get(element) ?? 0) + 1;
    holding.set(element, count);
    if (count === 1) element.setAttribute("data-places", "");
    return () => {
      const left = (holding.get(element) ?? 1) - 1;
      holding.set(element, left);
      if (!left) element.removeAttribute("data-places");
    };
  }, [box, held]);
}
