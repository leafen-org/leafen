import { clipboardEvent } from "../../../../shared-web/src/clipboardEvent";
import { rowHoldsCellFocus } from "@/lib/chosenItemFocus";

// The cells taking a paste now, each until it lets the focus go.
const taking = new WeakSet<HTMLElement>();
// A paste being handed to its cell, which the listeners let by.
let handing = false;

/**
 * Whether the cell's paste is the table's: the cell holds the focus itself,
 * or a link in its value does that a press opened elsewhere — an address, a
 * mail address, a phone number — the focus left on it as the person comes
 * back to paste.
 */
function takesPaste(cell: HTMLElement) {
  const holder = document.activeElement;
  if (holder === cell) return !rowHoldsCellFocus(cell);
  return Boolean(holder && cell.contains(holder) && holder.matches('[data-cell-editor] :is(a[target="_blank"], a[href^="mailto:"], a[href^="tel:"])'));
}

/**
 * A chosen cell, holding the focus itself, takes a paste as the table's paste
 * on a chosen cell (pasteOnTableCell): a value is written in place of the
 * cell's, a copy of cells spreads from it, and what writes no value — a
 * picture, a file — goes nowhere, never into the page's text nor at its end,
 * in Chrome and WebKit alike. The browsers send the paste elsewhere: Chrome,
 * the cell taking an input method's text with its EditContext
 * (chosenCellComposition.ts), into the editor a value written in it before
 * keeps, which put the words after that value's end ("Row two" with "gamma"
 * pasted made "Row twogamma"); WebKit into the line a press on the page's
 * words left its selection in (words into the line, a picture a block after
 * it, the cell as it was); and with the page's selection in no words, both to
 * the page's paste, which put a picture in a block at its end (a choice's
 * picker closed by a press on the page's words, the focus given back to its
 * cell). So the paste is stopped where it starts and handed to the cell, as
 * Chrome sends it to a chosen cell whose value was not written: already
 * prevented, the editors round the cell and the page leave it, and the
 * table's paste still reads it. One whose link holds the focus is chosen
 * first. A cell holding the focus for its row (a title
 * cell its row's menu gave it back to) and a phone's, which opens a sheet
 * instead, are left as they are.
 */
export function chosenCellTakesPaste(cell: HTMLElement) {
  if (cell.closest('[data-phone="true"]') || taking.has(cell) || (document.activeElement !== cell && !takesPaste(cell))) return;
  taking.add(cell);
  const paste = (event: ClipboardEvent) => {
    if (handing || !takesPaste(cell)) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    if (!event.clipboardData) return;
    cell.focus({ preventScroll: true });
    handing = true;
    const prevent = (handed: Event) => handed.preventDefault();
    cell.addEventListener("paste", prevent, { capture: true, once: true });
    try {
      cell.dispatchEvent(clipboardEvent("paste", event.clipboardData, { composed: true }));
    } finally {
      cell.removeEventListener("paste", prevent, { capture: true });
      handing = false;
    }
  };
  const left = () => {
    taking.delete(cell);
    window.removeEventListener("paste", paste, true);
    cell.removeEventListener("focusout", left);
  };
  // On the window, before the page's own and the document's listeners.
  window.addEventListener("paste", paste, true);
  cell.addEventListener("focusout", left);
}
