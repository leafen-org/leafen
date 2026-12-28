import { CELL_EDITOR_FIELD, keepCellChosen } from "./tableCellKeptChosen";

/**
 * Whether Shift and a press in a table found a cell's value being written, in
 * it or in another table on the page: the press only closes the editor, as
 * one on the room beside the table does, and its cell is left chosen. Chosen
 * instead, the row pressed had the bar over it while the next letters went
 * on into the cell still open.
 */
export function closesCellWritten(): boolean {
  const field = document.activeElement, cell = field?.closest<HTMLElement>("[data-table-cell]");
  if (!cell || !(field instanceof HTMLElement) || !field.matches(CELL_EDITOR_FIELD)) return false;
  keepCellChosen(cell);
  field.blur();
  return true;
}

/**
 * Takes back the click of a Shift+press that chose a table cell's row
 * (TableGridRow): the value it was pressed on — a date, a select's option, a
 * person, a related page — opens no picker and no page, inline or a full
 * page, chooses the row and opens nothing. Listened for on the cell itself,
 * as the click goes down to the value, so no value's own click has it; a
 * press that ends with no click (dragged away) lets it go at the next press.
 */
export function takeBackShiftPressClick(cell: HTMLElement) {
  const done = new AbortController();
  cell.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    done.abort();
  }, { capture: true, signal: done.signal });
  window.addEventListener("pointerdown", () => done.abort(), { capture: true, signal: done.signal });
}

/**
 * Text being written elsewhere as Shift and a press choose rows — a page's or a peek's title the focus was in, the
 * press leaving it there — is left, so the keys are the rows': with "1개 선택됨" over the table, Backspace took a letter
 * off the title.
 */
export function stopWritingElsewhere() {
  const active = document.activeElement;
  if (active instanceof HTMLElement && (active.isContentEditable || active.matches("input:not([type=checkbox]), textarea"))) active.blur();
}
