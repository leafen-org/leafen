import { useLayoutEffect, useRef, type RefObject } from "react";
import { rowHoldsCellFocus } from "@/lib/chosenItemFocus";
import { letHeldCellGo } from "./chosenCellHeld";

// The tables shown, each with what lets its range of cells go.
const tables = new Map<HTMLElement, { readonly current: { letCellsGo(): void } }>();

// A window over the page, whose tables are apart from those under it; a side peek's stand beside them.
export const WINDOW_OVER = ':is([role="dialog"], [role="alertdialog"], [data-page-peek], [data-row-peek-panel]):not([data-mode="side"])';

/**
 * Rows chosen in a table let its cells go. However rows come to be chosen
 * — a box, Shift and a press, a handle's menu, a drag, a step of ⌘Z — its
 * chosen cell, its range of cells and the cell it holds for a control are let
 * go, so ⌘C, ⌘X, ⌘D and Delete are the rows' that the bar over them counts.
 * Left chosen, the cell heard the keys first: with "1개 선택됨" over the
 * table, Delete and ⌘X emptied the cell of another row. So did one chosen in
 * another table on the page, Shift and a press leaving the focus where it
 * was: the tables beside each other choose one or the other together. A title
 * cell holding the focus for its row is no chosen cell (rowHoldsCellFocus).
 *
 * A cell the focus comes to lets no rows go: a menu of a chosen row's gives the
 * focus back to its title cell as it closes, before the row has it held
 * (overlayLayer.ts, focusChosenItem), and with the row let go so Delete took
 * the item's title.
 */
export function useRowsOrCells({ gridRef, chosenRows, letCellsGo }: {
  gridRef: RefObject<HTMLElement | null>;
  chosenRows: ReadonlySet<string> | undefined;
  /** Lets its range of cells go. */
  letCellsGo(): void;
}) {
  const latest = useRef({ letCellsGo });
  latest.current = { letCellsGo };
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
}
