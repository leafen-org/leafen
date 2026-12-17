// A file its person may see and not take — not download, copy or print —
// prints nothing by the keys, as the original's: the browser would print the
// page it is read on. Its menus' Print is greyed for the same reason.
import { useEffect } from "react";
import { pressed } from "./menus/keys";

/** While `held`, ⌘P (Ctrl+P) does nothing on the page. */
export function usePrintHeld(held: boolean): void {
  useEffect(() => {
    if (!held) return;
    const press = (event: KeyboardEvent) => {
      if (!pressed("Mod+P", event)) return;
      event.preventDefault();
      event.stopImmediatePropagation();
    };
    window.addEventListener("keydown", press, true);
    return () => window.removeEventListener("keydown", press, true);
  }, [held]);
}
