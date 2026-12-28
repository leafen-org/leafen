import { imeComposing } from "@/lib/fieldKeyBoundary";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { isTextField } from "@/lib/menuKeyboard";
import { cellLine, cellOnLine } from "./tableCellLine";
import { chooseCellByKey } from "./tableCellReveal";

type TabKey = {
  key: string; shiftKey: boolean; altKey: boolean; ctrlKey: boolean; metaKey: boolean; target: EventTarget | null;
  defaultPrevented: boolean; preventDefault(): void; stopPropagation(): void;
};

const plainTab = (event: TabKey) => event.key === "Tab" && !event.altKey && !event.ctrlKey && !event.metaKey && !event.defaultPrevented && !imeComposing(event);

/** The cell after a cell in its row, or before it with Shift; itself at the row's end, null outside a table. */
function cellBeside(cell: HTMLElement, back: boolean) {
  const grid = cell.closest<HTMLElement>('[role="grid"]');
  return grid ? cellOnLine(grid, cellLine(cell), Number(cell.dataset.colIndex) + (back ? -1 : 1)) ?? cell : null;
}

/**
 * Tab and Shift+Tab in what is written in the cell itself — a title, a text, a
 * number or an address — end it and choose the cell after or before it in its
 * row at once, as the cells' windows do (tabLeavesCellEditor), so the next
 * letter opens that one. Left to the browser, a title's Tab ringed its row's
 * own "열기" button and what was typed next was lost.
 */
export function tabLeavesCellField(event: TabKey & { currentTarget: HTMLElement }): boolean {
  const { target, currentTarget: cell } = event;
  if (!plainTab(event) || !(target instanceof HTMLElement) || !target.closest("[data-cell-editor]") || !(target.isContentEditable || isTextField(target))) return false;
  const beside = cellBeside(cell, event.shiftKey);
  if (!beside) return false;
  event.preventDefault();
  event.stopPropagation();
  chooseCellByKey(beside);
  return true;
}

/**
 * Tab and Shift+Tab in a table cell's own window over it — its files list
 * and the add window under it, a choice's (select, multi-select, status), a
 * person's or a relation's picker, what is typed in its search picked by
 * nothing — close it and choose the cell after or before it in its row, its
 * own staying chosen at the row's end. A date's window keeps Tab among its
 * own controls (its "오늘" ringed), and doesn't ask for this; nor does a part
 * of it that keeps its own Tab (`data-keeps-tab`: the add window's link tab,
 * going round its own controls; a file's name being written and its "⋯"
 * menu, not measured, going round the list as before). Whether the key was
 * taken.
 */
export function tabLeavesCellEditor(event: TabKey, opener: HTMLElement | null | undefined, close: () => void): boolean {
  if (!plainTab(event)) return false;
  if (event.target instanceof Element && event.target.closest("[data-keeps-tab]")) return false;
  const cell = opener?.closest<HTMLElement>("[data-table-cell]");
  const beside = cell && cellBeside(cell, event.shiftKey);
  if (!beside) return false;
  event.preventDefault();
  event.stopPropagation();
  close();
  // Once the closing has handed its own cell the focus back, the page kept where it is.
  giveFocusBack({ to: beside, keepScroll: true });
  return true;
}
