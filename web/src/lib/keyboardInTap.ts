import { appleTouchDevice } from "./iosViewport";
import { phoneScreen } from "./screenKind";

/**
 * iPhone Safari raises its keyboard only for a field focused in the tap
 * itself: a field the tap draws and focuses a frame on takes the caret with
 * the keyboard down, a second tap needed to type (in the iOS
 * simulator at 402: a thread's "↩"), where Android Chrome raises it. Called in
 * the tap, this focuses a field of its own out of sight, so the keyboard comes
 * now; the field drawn takes the focus from it and the keyboard stays up.
 * Gives what lets it go once that field has had its frame — it leaves, and the
 * keyboard with it, if nothing took the focus. Elsewhere it does nothing.
 * `traits` are the field's own keyboard settings (autocorrect and the like),
 * given to this one too: the keyboard opened for a field that corrects words
 * takes a row of suggestions, and kept it once the focus went on to a field
 * that doesn't. `atFoot` stands it at the window's foot, where a field that
 * stands on the keyboard is (a phone's search), so Safari makes room for the
 * keyboard as a tap on that field does — the window shortened to what shows;
 * from the middle it left the window whole and the page showed under its
 * address bar, between the field and the keyboard.
 */
export function keepKeyboardUpInTap(traits: Readonly<Record<string, string>> = {}, atFoot = false): () => void {
  if (typeof document === "undefined" || !appleTouchDevice() || !phoneScreen()) return () => {};
  const keeper = document.createElement("input");
  for (const [name, value] of Object.entries(traits)) keeper.setAttribute(name, value);
  keeper.setAttribute("aria-hidden", "true");
  keeper.tabIndex = -1;
  keeper.dataset.keyboardInTap = "true";
  // Its words 16px, so Safari doesn't zoom the page in to it; in the screen's middle, so nothing scrolls to it, or at its foot.
  Object.assign(keeper.style, {
    position: "fixed", ...(atFoot ? { bottom: "0" } : { top: "50%" }), left: "0", width: "1px", height: "1px", padding: "0", border: "0", opacity: "0", fontSize: "16px",
  });
  document.body.append(keeper);
  keeper.focus({ preventScroll: !atFoot });
  return () => {
    if (document.activeElement === keeper) keeper.blur();
    keeper.remove();
  };
}
