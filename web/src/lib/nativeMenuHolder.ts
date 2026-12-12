import { type RefObject, useEffect } from "react";

/**
 * Marks the box a menu is drawn in (`data-native-menu-holder`), where a
 * search field beside the menu gives up its ring while the keys ring one of
 * the menu's rows (styles.css). The box says so itself: asked of every
 * element ("one holding a menu as its child"), the question had the browser
 * work out again every box over a block as the block's "+ ⋮⋮" were put in
 * (some 60 boxes, 2 ms at CPU ×2).
 */
export function useNativeMenuHolder(menu: RefObject<HTMLElement | null>) {
  // After the drawing, the menu's element attached whichever component drew it.
  useEffect(() => {
    const holder = menu.current?.parentElement;
    if (!holder) return undefined;
    if (!holder.hasAttribute("data-native-menu-holder")) holder.setAttribute("data-native-menu-holder", "");
    // Kept while a menu stands in the box: one drawn again or another beside it.
    return () => {
      window.requestAnimationFrame(() => {
        if (!holder.querySelector(":scope > [data-native-menu]")) holder.removeAttribute("data-native-menu-holder");
      });
    };
  });
}

/** Drawn inside a menu's element, which a menu's collection draws after the menu itself: marks its box once it is there. */
export function NativeMenuHolderMark({ menu }: { menu: RefObject<HTMLElement | null> }) {
  useNativeMenuHolder(menu);
  return null;
}
