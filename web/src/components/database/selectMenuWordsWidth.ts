import { type RefObject, useLayoutEffect, useState } from "react";

/**
 * The width a select's open list needs for its longest choice's name whole:
 * the names measured in the font a drawn choice's name has, plus what the
 * list draws around a name (its edges, a choice's icon, check and gaps), as
 * the list is drawn now. Its choices are drawn in a window of the list that
 * scrolls (lib/usePickerWindow.ts), standing on their own and drawn a frame
 * or so after the list, so the list can't take its width from them; it is
 * read once the first of them is drawn. 0 while closed or unmeasured.
 */
export function useSelectMenuWordsWidth(menuRef: RefObject<HTMLElement | null>, nameSelector: string,
  names: readonly string[], measure: boolean): number {
  const [width, setWidth] = useState(0);
  useLayoutEffect(() => {
    if (!measure) return;
    let frame = 0, tries = 0;
    const read = () => {
      const menu = menuRef.current, drawn = menu?.querySelector<HTMLElement>(nameSelector);
      if (!menu || !drawn) {
        if (++tries < 10) frame = requestAnimationFrame(read);
        return;
      }
      const context = document.createElement("canvas").getContext("2d");
      if (!context) return;
      const style = getComputedStyle(drawn);
      // The shorthand reads empty where the font sets what it can't say —
      // the app's font-variant no-contextual, everywhere; its parts read.
      context.font = style.font || `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
      context.letterSpacing = style.letterSpacing === "normal" ? "0px" : style.letterSpacing;
      const widest = Math.max(0, ...names.map((name) => context.measureText(name).width));
      const around = menu.getBoundingClientRect().width - drawn.clientWidth;
      // A pixel over, for the browser's own rounding of the words drawn.
      setWidth(Math.ceil(widest + around) + 1);
    };
    read();
    return () => cancelAnimationFrame(frame);
  }, [menuRef, nameSelector, names, measure]);
  return measure ? width : 0;
}
