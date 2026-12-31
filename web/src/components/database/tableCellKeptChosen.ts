import { fieldEnter, imeComposing, imeContinuing } from "@/lib/fieldKeyBoundary";
import { rowChangedHere } from "@/lib/rowsChangedHere";
import { cellLine, cellLineName, cellOnLine } from "./tableCellLine";
import { lineRowId } from "./viewGroupLines";
import { carryChoiceWithRow } from "./tableChoiceCarried";
import type { TablePart } from "./tableInteractionModel";

/** A cell's own controls: what opens its editor (a number's, a choice's) or changes it (a checkbox). */
export const CELL_CONTROL = '[data-cell-editor] button, [data-cell-editor] input[type="checkbox"], [data-cell-editor] [role="checkbox"]';
/** What the keys write in a value's editor over its cell, not a checkbox's box. */
export const CELL_EDITOR_FIELD = '[data-cell-editor] :is(input:not([type="checkbox"]), textarea, [contenteditable="true"])';
/** An editor still open over a cell: a list or a window a button in it opened. Its row's sub-item toggle, open onto the rows under it, opens none. */
const EDITOR_OPEN = '[aria-expanded="true"]:not([data-subitem-toggle])';
const MODIFIERS = new Set(["Shift", "Control", "Alt", "Meta", "CapsLock", "Fn", "OS"]);

/**
 * Gives the cell focus back once its editor closed, unless focus went on
 * somewhere — or, `below`, the cell under it in its column where `below`,
 * the part of the table the cell stands in, has one, as a title's and a
 * text's editors left with Enter do. The choice is the line the cell stood on
 * as its editor closed: a row its new value moves or takes out leaves it
 * there — unless `followRow`, the row's own cell wherever it is, as in a table
 * counting its rows under them, which carries the choice with the row
 * (tableChoiceCarried.ts); in a grouped table the line of the group it stood
 * in (groupLineKept.ts).
 * Escape leaving any value's editor keeps its cell chosen, a second Escape
 * choosing its row — a title's and a text's too, words in them or not, their
 * editor opened by a press, by Enter or by a letter typed on the chosen cell,
 * and after ⌘Z in it (tableCellUndoneChoice.ts): the cell drawn chosen, a
 * letter then opening its editor with it, ↓ choosing the cell below.
 * A row the view had no more while it was written (useHeldCellEditor)
 * leaves none chosen. One not changed here goes by its row, whose line only
 * someone else's change can have moved.
 * The focus goes as the press that closed the editor ends, its change drawn
 * by then; where that press leaves it elsewhere (a picker still closing, a
 * step of the page's history), in the next frame. A key pressed before
 * that, the focus on the page's body meanwhile, chooses the cell at once
 * and goes to it, as if it had come a frame later. The page's selection
 * stands in the words just left until the cell has the focus: with the frame
 * late (a page just opened, a slow computer), a word an input method
 * composed for the cell went on in them.
 */
export function keepCellChosen(cell: HTMLElement, below: TablePart | false = false, followRow = false) {
  if (cell.closest('[data-row-held-out="true"]')) return;
  const grid = cell.closest<HTMLElement>('[role="grid"]');
  const row = cellLine(cell), column = cell.dataset.colIndex, rowId = lineRowId(cellLineName(cell) ?? "");
  let follows = followRow || carryChoiceWithRow(cell, Boolean(below));
  const onLine = (line: number) => follows ? null : cellOnLine(grid, line, column);
  let done = false;
  // Whether it chose the cell (or the one below): once, in the next frame or at a key before it.
  const choose = () => {
    if (done) return false;
    done = true;
    window.removeEventListener("keydown", early, true);
    window.removeEventListener("keydown", pressEnds);
    // An editor still open over it (a files list a link was just added in) keeps it unchosen.
    if (cell.querySelector(EDITOR_OPEN)) return false;
    const active = document.activeElement;
    // Focus its closing picker gave back to the cell's own button is no
    // choice.
    const handedBack = active instanceof HTMLElement && cell.contains(active) && active.matches(CELL_CONTROL);
    if (active && active !== document.body && !handedBack) return false;
    // Rows someone else brought in over it in that frame moved its line, not its row (rowsChangedHere.ts).
    follows ||= Boolean(rowId) && !rowChangedHere(rowId);
    const next = below && row + 1 < below.end ? (follows ? cellBelow(cell) : onLine(row + 1)) : null;
    // A row its value drew anew under another group leaves its cell gone: the line it stood on takes the focus
    // (useChosenCellOutlivesRow puts the choice on that line of its group).
    (next ?? onLine(row) ?? (cell.isConnected ? cell : cellOnLine(grid, row, column)))?.focus({ preventScroll: true });
    return true;
  };
  // A ⌘ or Ctrl chord (another ⌘Z) and a modifier alone stay the page's, the cell chosen in its frame.
  const early = (event: KeyboardEvent) => {
    const onPage = event.target === document.body || event.target === document.documentElement;
    if (!onPage || imeContinuing(event) || event.metaKey || event.ctrlKey || MODIFIERS.has(event.key) || !choose()) return;
    const chosen = document.activeElement;
    if (!(chosen instanceof HTMLElement) || chosen === document.body) return;
    // An input method's key goes on composing, in the cell now (chosenCellComposition.ts).
    if (imeComposing(event)) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    chosen.dispatchEvent(new KeyboardEvent("keydown", event));
  };
  // The last to hear the press that closes the editor, which that press goes no further than.
  const pressEnds = (event: KeyboardEvent) => {
    if (document.activeElement !== document.body || cell.querySelector(EDITOR_OPEN) || !choose()) return;
    if (fieldEnter(event)) event.preventDefault();
  };
  window.addEventListener("keydown", early, true);
  window.addEventListener("keydown", pressEnds);
  window.requestAnimationFrame(() => { choose(); });
}

function cellBelow(cell: HTMLElement) {
  return cellOnLine(cell.closest('[role="grid"]'), cellLine(cell) + 1, cell.dataset.colIndex);
}
