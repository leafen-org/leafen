import { createContext, useContext, useLayoutEffect, type RefObject } from "react";

/**
 * Holds the row a cell's window opens from — its options, people, pages, date,
 * files, formula — till what it gives is called: the window stays open where
 * it opened, and what is picked in it goes to that row, while the first pick
 * or someone else's edit takes the row out of the view or to another place in
 * it (useHeldCellEditor). None where the opener stands in no row's cell.
 */
export type CellPickerHold = (opener: Element | null | undefined) => (() => void) | undefined;
/** A table's hold on its rows, for the windows opened from its cells; null where a value shows in no table. */
export const CellPickerHoldContext = createContext<CellPickerHold | null>(null);

/** Holds the opener's row while the window opened from it shows: every frame a cell's window stands in calls it, on a screen or a phone. */
export function useCellPickerHold(openerRef: RefObject<Element | null> | undefined) {
  const hold = useContext(CellPickerHoldContext);
  useLayoutEffect(() => hold?.(openerRef?.current), [hold, openerRef]);
}

/** The same for a window another component draws, held while this shows beside it: a formula's editor, a button's settings and its question. */
export function CellPickerHeld({ openerRef }: { openerRef: RefObject<Element | null> }) {
  useCellPickerHold(openerRef);
  return null;
}

/** Moves an editor box by `x` and `y` from over its cell: none, its opening, or opening next, over its own cell. */
export function standBack(editor: HTMLElement, x = 0, y = 0) {
  for (const [name, shift] of [["--cell-editor-hold-x", x], ["--cell-editor-hold-y", y]] as const) {
    const written = editor.style.getPropertyValue(name);
    if (shift) { if (written !== `${shift}px`) editor.style.setProperty(name, `${shift}px`); }
    else if (written) editor.style.removeProperty(name);
  }
}

/** How far a cell held for its window now stands from where the window opened over it (standBack). */
export function heldBack(cell: HTMLElement): { x: number; y: number } {
  const box = cell.querySelector<HTMLElement>("[data-cell-editor]");
  const shift = (name: string) => Number.parseFloat(box?.style.getPropertyValue(name) || "0") || 0;
  return { x: shift("--cell-editor-hold-x"), y: shift("--cell-editor-hold-y") };
}
