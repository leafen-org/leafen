import { imeComposing } from "@/lib/fieldKeyBoundary";
import { rowHoldsCellFocus } from "@/lib/chosenItemFocus";
import { typeTextIntoChosenCell } from "./tableCellKeys";

// The edits that bring text with no key of their own: the emoji window's, dictation's, an input method's commit, a key
// whose text the cell does not take as a letter.
const TEXT_WITHOUT_KEY = new Set(["insertText", "insertReplacementText"]);
// The cells guarded now, each with what lets it go.
const guarded = new WeakMap<HTMLElement, () => void>();

/**
 * A chosen cell, holding the focus itself, that takes no text there
 * (chosenCellComposition.ts) in a browser with no EditContext (Safari,
 * Firefox, the desktop app on a Mac): the text that comes with no key of its
 * own never goes into the page's words. WebKit puts such text where the
 * page's own selection stands, and a press on the page's words while a cell's
 * value was written leaves it there, the cell chosen
 * (useCellChosenAfterPressAway): the text went into the line pressed. A cell
 * that takes typing — under a touch screen, whose keyboard a place taking text
 * would raise, or until the press that chose it is painted — starts its
 * editing with it, as a letter typed on it does; one that takes none — a
 * date's, a title cell holding the focus for its row — lets it go nowhere. An
 * input method's first key lets that selection go before the cell takes the
 * key (typeIntoChosenCell), so what it composes goes into the editor the key
 * opens, or nowhere, not into the line. Until the cell lets the focus go, or
 * what this answers is called.
 */
export function chosenCellTakesTextWithoutKey(cell: HTMLElement): () => void {
  const now = guarded.get(cell);
  if (now) return now;
  if (cell.closest('[data-phone="true"]')) return () => undefined;
  const input = (event: InputEvent) => {
    if (document.activeElement !== cell || !TEXT_WITHOUT_KEY.has(event.inputType)) return;
    event.preventDefault();
    event.stopPropagation();
    const text = event.data ?? event.dataTransfer?.getData("text/plain") ?? "";
    // Once the edit it stopped is over, which WebKit is still in.
    if (text && cell.dataset.cellTyping && !rowHoldsCellFocus(cell)) queueMicrotask(() => {
      if (document.activeElement === cell) typeTextIntoChosenCell(cell, text);
    });
  };
  const keyDown = (event: KeyboardEvent) => {
    const selection = imeComposing(event) ? window.getSelection() : null;
    if (selection?.anchorNode && !cell.contains(selection.anchorNode)) selection.removeAllRanges();
  };
  const letGo = () => {
    guarded.delete(cell);
    document.removeEventListener("beforeinput", input, true);
    cell.removeEventListener("keydown", keyDown, true);
    cell.removeEventListener("blur", letGo);
  };
  guarded.set(cell, letGo);
  document.addEventListener("beforeinput", input, true);
  cell.addEventListener("keydown", keyDown, true);
  cell.addEventListener("blur", letGo);
  return letGo;
}
