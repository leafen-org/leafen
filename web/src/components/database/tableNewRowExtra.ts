import { createContext, useContext, type ReactNode } from "react";
import type { ViewNoResultsCommands } from "./DatabaseNoResults";

/**
 * What sits by a view's "+ 새 페이지", made for the view's settings as its
 * reader has them (its filters theirs until saved for everyone): a relation
 * tab's "↗ 기존 항목 연결" — beside a table's or a list's, under each board
 * column's and under a gallery's tile; a calendar, timeline or chart has
 * none.
 */
export const NewPageExtraContext = createContext<((config: Readonly<Record<string, unknown>>) => ReactNode) | null>(null);

/** What sits by the view's "+ 새 페이지", for its settings as shown. */
export function useNewPageExtra(config: Readonly<Record<string, unknown>> | undefined): ReactNode {
  const extra = useContext(NewPageExtraContext);
  return extra ? extra(config ?? {}) : null;
}

/** A table's lines as shown: each row's id and the row it is a sub-item of. */
type ShownLine = { row: { id: string; parentId: string | null } };
type ShownRows = { rows: readonly ShownLine[]; groups: readonly { key: string; rows: readonly ShownLine[] }[] };

/**
 * A row made in a table while its search is on: the search is cleared, its
 * box staying open and empty, so the new row shows among all the rows; one
 * made at the end goes right after the last row the search showed (in its
 * group, under the same parent), not after the rows it hid. Its title
 * takes the caret as any new row's, where the table shows it
 * (madeRowLeftOut). Returns the row the new one goes after.
 */
export function tableRowAfterSearch(search: unknown, clearSearch: (() => void) | undefined, shown: ShownRows,
  parentId: string | null, afterRowId: string | null, beforeRowId: string | undefined, groupKey: string | undefined): string | null {
  if (typeof search !== "string" || !search.trim() || !clearSearch) return afterRowId;
  clearSearch();
  if (afterRowId || beforeRowId) return afterRowId;
  const lines = groupKey === undefined ? shown.rows : shown.groups.find(({ key }) => key === groupKey)?.rows ?? [];
  const last = [...lines].reverse().find(({ row }) => row.parentId === parentId);
  return last?.row.id ?? null;
}

/**
 * A row made from a table, once its place is known: whether the table leaves
 * it out (`drawn` false) — a table showing its first rows, a search the press
 * cleared bringing back more than those with the new row past them, behind
 * "더 불러오기". Left out, it takes no caret: the search box stays open,
 * emptied, with the caret in it, and what was typed meanwhile goes there, the
 * caller doing nothing more for the row. Shown after a press in the view its
 * search left empty (`emptied`), the box is put away and the row's title takes
 * the caret, as any new row's.
 */
export function madeRowLeftOut(drawn: boolean, emptied: boolean, search: Pick<ViewNoResultsCommands, "clearSearch" | "closeSearch">,
  inView: Element | null): boolean {
  if (drawn) {
    if (emptied) search.closeSearch?.();
    return false;
  }
  search.clearSearch?.({ currentTarget: inView });
  return true;
}
