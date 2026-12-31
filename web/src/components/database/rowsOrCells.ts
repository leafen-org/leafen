import { useEffect, useLayoutEffect, useRef, type RefObject } from "react";
import { rowHoldsCellFocus } from "@/lib/chosenItemFocus";
import { letHeldCellGo } from "./chosenCellHeld";

// The tables shown, each with what lets its range of cells go and what makes one of its rows' cells.
const tables = new Map<HTMLElement, { readonly current: { letCellsGo(): void; chooseCells(lines: readonly string[], column: number): void } }>();

/**
 * The rows chosen in a table become their title cells (Enter): `cell`, the
 * topmost one's, chosen and the focus on it, the others' its range with it —
 * a letter writes that one, Delete empties them all, and Escape chooses the
 * rows again. `lines` are the rows' lines in the order shown.
 */
export function chooseTitlesOfRows(cell: HTMLElement, lines: readonly string[]) {
  cell.focus();
  if (lines.length < 2) return;
  for (const [table, { current }] of tables) if (table.contains(cell)) current.chooseCells(lines, Number(cell.dataset.colIndex));
}

// A window over the page, whose tables are apart from those under it; a side peek's stand beside them.
export const WINDOW_OVER = ':is([role="dialog"], [role="alertdialog"], [data-page-peek], [data-row-peek-panel]):not([data-mode="side"])';

/**
 * A table chooses rows or cells, never both. However rows come to be chosen
 * — a box, Shift and a press, a handle's menu, a drag, a step of ⌘Z — its
 * chosen cell, its range of cells and the cell it holds for a control are let
 * go, so ⌘C, ⌘X, ⌘D and Delete are the rows' that the bar over them counts;
 * and however a cell is chosen, by Tab from a row's box too, the rows are.
 * Left chosen, the cell heard the keys first: with "1개 선택됨" over the
 * table, Delete and ⌘X emptied the cell of another row. So did one chosen in
 * another table on the page, Shift and a press leaving the focus where it
 * was: the tables beside each other choose one or the other together. A title
 * cell holding the focus for its row is no chosen cell (rowHoldsCellFocus).
 *
 * What closes over a chosen row and gives the focus back to that cell — the
 * row's menu, a window opened from it — marks it held first, so the row stays
 * chosen and Delete is the row's (chosenItemFocus.ts, holdForChosenRow).
 */
export function useRowsOrCells({ gridRef, chosenRows, letCellsGo, letRowsGo, chooseCells }: {
  gridRef: RefObject<HTMLElement | null>;
  chosenRows: ReadonlySet<string> | undefined;
  /** Lets its range of cells go. */
  letCellsGo(): void;
  letRowsGo(): void;
  /** Makes a range of the cells these lines have in a column, from the first line's. */
  chooseCells(lines: readonly string[], column: number): void;
}) {
  const latest = useRef({ chosenRows, letCellsGo, letRowsGo, chooseCells });
  latest.current = { chosenRows, letCellsGo, letRowsGo, chooseCells };
  useLayoutEffect(() => {
    const grid = gridRef.current;
    if (!grid) return;
    tables.set(grid, latest);
    return () => { tables.delete(grid); };
  }, [gridRef]);
  useLayoutEffect(() => {
    const grid = gridRef.current;
    if (!grid || !chosenRows?.size) return;
    const active = document.activeElement, over = grid.closest(WINDOW_OVER);
    for (const [table, { current }] of tables) {
      if (table.closest(WINDOW_OVER) !== over) continue;
      current.letCellsGo();
      letHeldCellGo(table);
      if (active instanceof HTMLElement && active.matches("[data-table-cell]") && table.contains(active) && !rowHoldsCellFocus(active)) active.blur();
    }
  }, [chosenRows, gridRef]);
  useEffect(() => {
    const grid = gridRef.current;
    if (!grid) return;
    const cellChosen = ({ target }: FocusEvent) => {
      if (latest.current.chosenRows?.size && target instanceof HTMLElement && target.matches("[data-table-cell]") && !rowHoldsCellFocus(target)
        && target.closest(WINDOW_OVER) === grid.closest(WINDOW_OVER)) latest.current.letRowsGo();
    };
    document.addEventListener("focusin", cellChosen);
    return () => document.removeEventListener("focusin", cellChosen);
  }, [gridRef]);
}
