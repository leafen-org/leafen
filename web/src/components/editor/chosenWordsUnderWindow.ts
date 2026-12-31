import { TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { drawnLayers, onLayersChanged } from "@/lib/overlayLayer";
import { touchScreen } from "@/lib/screenKind";

/**
 * Words chosen in a page's text stay chosen under a window opened from what
 * stands in it — another line's date, a to-do's due date or people, a
 * callout's icon, a code block's language — and are the person's again as it
 * closes, by Escape or a press beside it: ⌘X, ⌘V and a letter act on them.
 * The view keeps them all along, but the closing left the focus on what
 * opened the window or on nothing, where a paste went to the page's end, out
 * of sight. Taken out by someone else meanwhile, they leave the caret where
 * they stood. A caret with nothing chosen isn't given back: the closing's
 * focus is as it was.
 *
 * Asked of every window at once, as the layers change, not of each: what a
 * window did to the text (a date deleted, the caret put after an equation)
 * has given the text the focus by then, and stays.
 */
export function keepChosenWordsUnderWindows(view: EditorView, chosenBlocks: () => ReadonlySet<string> | undefined): () => void {
  const page = view.dom.ownerDocument;
  const chosen = () => !view.isDestroyed && view.state.selection instanceof TextSelection && !view.state.selection.empty;
  // A press on what stands in this view's text with words of it chosen, and then the window it opened.
  let pressed = false, under = false, frame = 0;
  const press = (event: PointerEvent) => {
    const at = event.target;
    if (under || !event.isTrusted) return;
    pressed = event.button === 0 && at instanceof Element && at.closest(".ProseMirror") === view.dom && chosen() && !touchScreen();
  };
  // The focus is on nothing, or on what stands in the text and takes no writing.
  const left = () => {
    const active = page.activeElement;
    return !active || active === page.body || active !== view.dom && view.dom.contains(active) && !(active instanceof HTMLElement && active.isContentEditable)
      && !active.matches("input, textarea, select");
  };
  const back = () => {
    if (view.isDestroyed || !view.dom.isConnected || !view.editable || chosenBlocks()?.size || drawnLayers().length || !left()) return;
    view.focus();
  };
  const changed = () => {
    if (drawnLayers().length) {
      if (pressed && !under) under = chosen();
      pressed = false;
      return;
    }
    if (!under) return;
    under = false;
    back();
    // The closing may give the focus itself once it is painted (giveFocusBack).
    window.cancelAnimationFrame(frame);
    frame = window.requestAnimationFrame(() => { frame = window.requestAnimationFrame(back); });
  };
  page.addEventListener("pointerdown", press, { capture: true, passive: true });
  const unlisten = onLayersChanged(changed);
  return () => {
    window.cancelAnimationFrame(frame);
    page.removeEventListener("pointerdown", press, true);
    unlisten();
  };
}
