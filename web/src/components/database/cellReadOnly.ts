import { createContext, useContext } from "react";

/**
 * Whether the property cell drawn here only shows its value: a locked page's
 * table draws the same cells as when it may be edited, and only this flips.
 * Its parts that edit take no keyboard stop and do not wake; the table's
 * room for them takes no pointer (TableGridRow), but what its value names
 * still opens: a link, a formula's too, a file, a related page, a rollup's
 * page (DatabaseTableRows.module.css). A card's or a list row's value sets
 * it too where it only shows (CardValuePress), a related page on it then a
 * link to that page, not the card's press.
 */
export const CellReadOnlyContext = createContext(false);

export function useCellReadOnly() {
  return useContext(CellReadOnlyContext);
}

/** What a cell's part that edits takes while its cell only shows its value. */
export function readOnlyStop(readOnly: boolean) {
  return readOnly ? { tabIndex: -1, "aria-disabled": true } as const : null;
}
