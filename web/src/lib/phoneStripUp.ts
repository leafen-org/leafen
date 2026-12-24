import { useLayoutEffect } from "react";

// How many lines' strips stand now: one may come as another goes.
let up = 0;

/**
 * Marks the root while a phone's strip of a line's editing tools stands at
 * the window's foot, on a keyboard or alone, for what else stands along that
 * foot to leave it its place (shell/cornerCardPlace.css).
 */
export function usePhoneStripUp(shown: boolean) {
  useLayoutEffect(() => {
    if (!shown) return undefined;
    const root = document.documentElement;
    up += 1;
    root.setAttribute("data-phone-strip-up", "");
    return () => {
      up -= 1;
      if (!up) root.removeAttribute("data-phone-strip-up");
    };
  }, [shown]);
}
