import { useEffect, useLayoutEffect, useRef, type RefObject } from "react";
import { cellLine } from "./tableCellLine";
import { lineGroup, lineRowId } from "./viewGroupLines";
import { carriedChoiceOf, carriedLine, dropCarriedChoice, tableCarriesChoice } from "./tableChoiceCarried";
import { groupLineKept } from "./groupLineKept";
import { useViewSwitchLetsGo } from "./viewPanel";
import { fieldEnter } from "@/lib/fieldKeyBoundary";

type Place = { line: string; row: number; column: number; cell: HTMLElement };

// How long a choice handed back by a closing picker may still be put back on
// its line: the picker gives the focus back within a frame or two.
const HANDED_BACK_MS = 1000;

// A line chosen once the table has written where its rows now stand
// (TableGrid's writeRowPlaces, later in the same drawing), which it is read by.
function chooseLine(focus: { readonly current: (row: number, column: number) => void }, line: number, column: number) {
  queueMicrotask(() => focus.current(line, column));
}

/**
 * A chosen cell is a place in the table, a line and a column: a row its new
 * value moves elsewhere (a sort) or takes out of the view (a filter) leaves
 * the choice on the line it stood on, now another row's — in a grouped
 * table that line of its group, a row sent to another group above it too
 * (groupLineKept.ts) — and Escape and the arrows go on from there; a row taken away under it — a new row taken back
 * with ⌘Z, one another tab removed — leaves it on the same line, the last
 * one when it was past the end. A value picked in a picker over the table is
 * the cell's too: the picker gives the choice back on the line the cell
 * stood on. A table counting its rows under them carries the choice of a
 * cell whose editor or picker closed with the cell's row instead, on the line
 * under it after Enter (tableChoiceCarried.ts); a value cleared on the chosen
 * cell or a step back keeps the line there too. A cell left by a press or a
 * key elsewhere hands nothing on.
 * `lines` are the rows' lines shown, in order (viewGroupLines.ts): a row
 * under two groups stands on two.
 *
 * Lines of another view lost no row: a view's tab pressed — a table, a
 * grouped table, a board, a list — leaves what the table chose behind: a
 * chosen cell, a range or chosen rows, the new view chooses nothing and the
 * page stays where it was, the focus on the tab pressed (Tab the next tab, a
 * letter nowhere), and coming back to the table chooses nothing either (a
 * window closing on another view gives it no focus back,
 * useViewSwitchGivesNoFocusBack). The range goes at the same switch
 * (useViewSwitchLetsGo, useTableCellRange).
 */
export function useChosenCellOutlivesRow(
  gridRef: RefObject<HTMLElement | null>,
  lines: readonly string[],
  focusCell: (row: number, column: number) => void,
) {
  // The cell holding the focus now, and the last one that held it.
  const chosen = useRef<Place | null>(null);
  const last = useRef<Place | null>(null);
  // A row moved while the focus was away (a picker open over the table): the
  // line its cell held, until the focus comes back to that cell.
  const pinned = useRef<{ place: Place; to: number; until: number } | null>(null);
  // The lines the table showed last, which a line left behind is counted among.
  const shown = useRef(lines);
  const focus = useRef(focusCell);
  focus.current = focusCell;
  useEffect(() => {
    const grid = gridRef.current;
    if (!grid) return;
    const onFocusIn = (event: FocusEvent) => {
      // The cell itself, or a value's button or editor in it.
      const cell = event.target instanceof HTMLElement ? event.target.closest<HTMLElement>("[data-table-cell]") : null;
      // The chosen cell taking the focus back at once is no new choice: React
      // gives it back after moving the element of a row its new value sent
      // further down. It keeps the line it was chosen on, which the lines'
      // check below compares, as it does for a row sent up past the others.
      if (cell && event.target === cell && chosen.current?.cell === cell) return;
      const line = cell?.closest("[data-table-line]")?.getAttribute("data-table-line");
      const at = cell && line ? { line, row: cellLine(cell), column: Number(cell.dataset.colIndex), cell } : null;
      if (at) last.current = at;
      const place = at && event.target === cell ? at : null;
      chosen.current = place;
      const pin = pinned.current;
      pinned.current = null;
      // A table carrying the choice with its row gives it back where the row stands. The focus comes back to the
      // row's cell, or, its row drawn anew under another group, to the cell on the line it stood on.
      if (!place || !pin || pin.until < performance.now() || pin.place.column !== place.column
        || (pin.place.line !== place.line && pin.place.row !== place.row) || pin.to === place.row || carriedChoiceOf(grid)) return;
      // A group its row left empty went with it: none is chosen.
      if (pin.to < 0) place.cell.blur();
      else chooseLine(focus, pin.to, pin.place.column);
    };
    // A cell still drawn once its focus left was left on purpose; one gone
    // with its row keeps its place for the rows that follow.
    const onFocusOut = (event: FocusEvent) => {
      const left = chosen.current;
      if (!left || event.target !== left.cell) return;
      queueMicrotask(() => {
        if (chosen.current === left && left.cell.isConnected && document.activeElement !== left.cell) chosen.current = null;
      });
    };
    // A press, or a key that moves on, is the person's own choice.
    const unpin = (event: Event) => {
      if (event instanceof KeyboardEvent && (event.key === "Escape" || fieldEnter(event))) return;
      pinned.current = null;
      dropCarriedChoice(grid);
    };
    grid.addEventListener("focusin", onFocusIn);
    grid.addEventListener("focusout", onFocusOut);
    document.addEventListener("pointerdown", unpin, true);
    document.addEventListener("keydown", unpin, true);
    return () => {
      grid.removeEventListener("focusin", onFocusIn);
      grid.removeEventListener("focusout", onFocusOut);
      document.removeEventListener("pointerdown", unpin, true);
      document.removeEventListener("keydown", unpin, true);
    };
  }, [gridRef]);
  // Another view's lines: the choice stays behind, handing nothing on (ahead of the lines' own check below).
  useViewSwitchLetsGo(gridRef, () => { chosen.current = last.current = pinned.current = null; });
  useLayoutEffect(() => {
    const grid = gridRef.current;
    const before = shown.current;
    shown.current = lines;
    // The row of a cell whose editor or picker just closed carries the choice (tableChoiceCarried.ts).
    const carry = grid && carriedChoiceOf(grid);
    const carriedTo = carry ? carriedLine(carry, lines) : -1;
    if (grid && carry && carriedTo >= 0) {
      pinned.current = null;
      // Read by its row's line: the rows' places are written later in this drawing (chooseLine).
      const line = lines[carriedTo], column = Number(carry.column);
      const cell = grid.querySelector<HTMLElement>(`[data-table-line="${CSS.escape(line)}"] [data-table-cell][data-col-index="${column}"]`);
      if (cell && document.activeElement === cell) chosen.current = last.current = { line, row: carriedTo, column, cell };
      else chooseLine(focus, carriedTo, column);
      return;
    }
    const left = chosen.current;
    if (left && (!left.cell.isConnected || lines[left.row] !== left.line)) {
      chosen.current = null;
      const focused = document.activeElement;
      // The focus gone with its row, or the cell holding it moved off its line.
      if ((focused === left.cell || !focused || focused === document.body || !focused.isConnected) && lines.length) {
        const to = groupLineKept(left, before, lines);
        if (to >= 0) chooseLine(focus, to, left.column);
        else if (focused === left.cell && left.cell.isConnected) left.cell.blur();
      }
      return;
    }
    // Moved while a picker over the table held the focus: its line waits for the focus to come back — unless the
    // table carries the choice with its row, the picker giving it back where the row stands. A row gone from the
    // view leaves it on its line by itself (keepCellChosen); one sent to another group stands under that group's
    // name, its line of its own group waiting the same way.
    const away = last.current;
    if (!away || !grid || grid.contains(document.activeElement) || lines[away.row] === away.line) return;
    const there = lines.includes(away.line);
    if (there ? tableCarriesChoice(grid) : lineGroup(away.line) === undefined || !lines.some((line) => lineRowId(line) === lineRowId(away.line))) return;
    pinned.current = { place: away, to: groupLineKept(away, before, lines), until: performance.now() + HANDED_BACK_MS };
  }, [gridRef, lines]);
}
