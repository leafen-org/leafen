import { arrangeMenu, type MenuLine } from "@/lib/menuOrder";
import type { MenuPartName } from "../MenuPartTitle";

/** What a column menu's row says of its place: its line, a line before it, and the name of the part it opens. */
export type ColumnMenuPlace = { key: MenuLine; dividerBefore?: boolean; title?: MenuPartName };

/**
 * A column menu's rows as it lists them (menuOrder's "column"): what changes
 * in this view alone, what changes in every view, then its deletion, a line
 * between them. The two parts are named where a menu has both; one that holds
 * a part alone, as a locked database's, has nothing to tell apart.
 */
export function columnMenuInOrder<Row extends ColumnMenuPlace>(rows: readonly Row[]): Row[] {
  const parts = arrangeMenu("column", rows, (row) => row.key);
  const named = parts.filter((part) => part.title).length > 1;
  return parts.flatMap(({ title, rows: own }, part) => own.map((row, index) => ({
    ...row, dividerBefore: index === 0 && part > 0, title: index === 0 && named ? title : undefined,
  })));
}
