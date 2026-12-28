import type { KeyboardEvent } from "react";
import { chordLetter, primaryModifier } from "@/lib/keyboardShortcuts";
import { requestPageUndo } from "./pageUndo";

/**
 * ⌘Z while the menu a paste opened is up takes the paste back, the menu
 * going with it: the menu holds the keys, and kept these for itself, so the
 * paste could be undone only once Escape had closed it. ⌘⇧Z steps forward
 * the same way. Whether the key was one of them.
 */
export function undoesPasteUnderMenu(event: KeyboardEvent, pageId: string, close: (refocus: boolean) => void) {
  const key = chordLetter(event);
  if (!primaryModifier(event) || event.altKey || (key !== "z" && key !== "y")) return false;
  event.preventDefault();
  close(true);
  requestPageUndo(pageId, event.shiftKey || key === "y");
  return true;
}
