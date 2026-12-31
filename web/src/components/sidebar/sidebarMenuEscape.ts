import { useEffect, useRef } from "react";
import { endedWord, fieldEscape } from "@/lib/fieldKeyBoundary";

/**
 * Escape closes an open sidebar menu's last opened part wherever the keys
 * are; a part that answers Escape itself stops it. Pressed in the middle of a
 * word being put together in the menu's search, it ends the word and nothing
 * else: the menu goes by the next.
 */
export function useMenuEscape(open: boolean, onEscape: (event: KeyboardEvent) => void) {
  const handler = useRef(onEscape);
  handler.current = onEscape;
  useEffect(() => {
    if (!open) return undefined;
    const listener = (event: KeyboardEvent) => {
      if (event.defaultPrevented || !fieldEscape(event)) return;
      event.preventDefault();
      if (!endedWord(event)) handler.current(event);
    };
    // Before the page's own Escape (a peek, a selection) hears it.
    document.addEventListener("keydown", listener, true);
    return () => document.removeEventListener("keydown", listener, true);
  }, [open]);
}
