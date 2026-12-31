import type { ComponentProps } from "react";
import { CellReadOnlyContext } from "./cellReadOnly";
import { PropValue } from "./PropValue";

/**
 * A table cell's value drawn without its property's cell, where it only
 * shows (a locked row's, or a table with nothing to edit it by): what it
 * names still opens, its links and its related pages (cellReadOnly.ts).
 */
export function ShownCellValue(props: Omit<ComponentProps<typeof PropValue>, "linksOpen" | "presentation">) {
  return <CellReadOnlyContext.Provider value><PropValue {...props} linksOpen presentation="cell" /></CellReadOnlyContext.Provider>;
}
