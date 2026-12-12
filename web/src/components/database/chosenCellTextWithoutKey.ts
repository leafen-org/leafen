import { imeComposing } from "@/lib/fieldKeyBoundary";
import { rowHoldsCellFocus } from "@/lib/chosenItemFocus";
import { afterNextPaint } from "@/lib/afterPress";
import { holdCellComposition, releaseCellComposition } from "./cellCompositionRelease";
import { holdCellTextPlace } from "./chosenCellTextSink";
import { typeTextIntoChosenCell } from "./tableCellKeys";

// The edits that bring text with no key of their own: the emoji window's, dictation's, an input method's commit, a key
// whose text the cell does not take as a letter.
const TEXT_WITHOUT_KEY = new Set(["insertText", "insertReplacementText"]);
// The cells taking it now, each until it lets the focus go.
const taking = new WeakSet<HTMLElement>();

/** Whether the page's selection stands in words that can be written in: a page's line, a field. */
function selectionInEditing() {
  const selection = window.getSelection();
  const at = selection?.anchorNode;
  const element = at instanceof Element ? at : at?.parentElement;
  return Boolean(element && (element instanceof HTMLElement && element.isContentEditable || element.closest("input, textarea")));
}

/**
 * A chosen cell, holding the focus itself, in a browser with no EditContext
 * (WebKit: Safari and the desktop app; chosenCellComposition.ts takes it
 * where there is one): the text that comes to it with no key of its own
 * starts its editing, in place of its value, as a letter typed on it does and
 * as Chrome's cell takes it — never the page's words. WebKit puts such text
 * where the page's own selection stands, and a press on the page's words
 * while a cell's value was written leaves it there, the cell chosen
 * (useCellChosenAfterPressAway): the text went into the line pressed. With
 * the selection in no words that can be written in — none at all as a
 * choice's picker closed by a press on the page's words gives the focus back
 * to its cell — the cell holds it in an unseen editing place of its own, from
 * the frame after the one that shows it chosen, so the text comes to it all
 * the same (chosenCellTextSink.ts); nothing else written there stays, a press
 * lets it go before it does its own work, and the cell takes it again after
 * the press if it keeps the focus. A cell that takes no typing — a title cell
 * holding the focus for its row — lets it go. An input method's first key
 * lets that selection go before the cell takes the key (typeIntoChosenCell),
 * so what it composes goes into the editor the key opens, or nowhere, not
 * into the line. Until the cell lets the focus go.
 */
export function chosenCellTakesTextWithoutKey(cell: HTMLElement) {
  if (cell.closest('[data-phone="true"]') || taking.has(cell)) return;
  taking.add(cell);
  let place: ((keepFocus: boolean) => void) | null = null;
  const letPlaceGo = (keepFocus: boolean) => {
    const release = place;
    place = null;
    release?.(keepFocus);
  };
  const holdPlace = () => {
    if (place || !taking.has(cell) || document.activeElement !== cell || !cell.dataset.cellTyping || rowHoldsCellFocus(cell)
      || !window.matchMedia("(pointer: fine)").matches || selectionInEditing() || window.getSelection()?.isCollapsed === false) return;
    place = holdCellTextPlace(cell);
    // Whatever opens one of the cell's fields lets it go first (tableCellKeys).
    if (place) holdCellComposition(cell, () => letPlaceGo(true));
  };
  const input = (event: InputEvent) => {
    if (document.activeElement !== cell) return;
    if (!TEXT_WITHOUT_KEY.has(event.inputType)) {
      // The cell's own place keeps nothing a key or a command would write there.
      if (place && event.target === cell) event.preventDefault();
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    const text = event.data ?? event.dataTransfer?.getData("text/plain") ?? "";
    // Once the edit it stopped is over, which WebKit is still in.
    if (text && cell.dataset.cellTyping && !rowHoldsCellFocus(cell)) queueMicrotask(() => {
      if (document.activeElement === cell) typeTextIntoChosenCell(cell, text);
    });
  };
  const keyDown = (event: KeyboardEvent) => {
    if (!imeComposing(event)) return;
    letPlaceGo(true);
    const selection = window.getSelection();
    if (selection?.anchorNode && !cell.contains(selection.anchorNode)) selection.removeAllRanges();
  };
  const again = () => {
    window.removeEventListener("pointerup", again, true);
    window.removeEventListener("pointercancel", again, true);
    afterNextPaint(holdPlace);
  };
  const press = () => {
    if (!place) return;
    letPlaceGo(true);
    window.addEventListener("pointerup", again, true);
    window.addEventListener("pointercancel", again, true);
  };
  const left = () => {
    taking.delete(cell);
    letPlaceGo(false);
    releaseCellComposition(cell);
    document.removeEventListener("beforeinput", input, true);
    window.removeEventListener("pointerdown", press, true);
    cell.removeEventListener("keydown", keyDown, true);
    cell.removeEventListener("blur", left);
  };
  document.addEventListener("beforeinput", input, true);
  window.addEventListener("pointerdown", press, true);
  cell.addEventListener("keydown", keyDown, true);
  cell.addEventListener("blur", left);
  afterNextPaint(holdPlace);
}
