import { createContext, useContext } from "react";

/**
 * Whether the property cell drawn here only shows its value: a locked page's
 * table draws the same cells as when it may be edited, and only this flips.
 * Its parts that edit take no keyboard stop and do not wake; the table's
 * room for them takes no pointer (TableGridRow).
 */
export const CellReadOnlyContext = createContext(false);

export function useCellReadOnly() {
  return useContext(CellReadOnlyContext);
}

/** What a cell's part that edits takes while its cell only shows its value. */
export function readOnlyStop(readOnly: boolean) {
  return readOnly ? { tabIndex: -1, "aria-disabled": true } as const : null;
}
