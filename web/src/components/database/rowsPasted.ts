import { useEffect, useRef } from "react";

/** Takes rows as copies of them in the database; false where one is no row of its now, or none can be made. */
type RowsPasted = (rowIds: readonly string[]) => boolean;

// By its block, the database shown as its own page, which takes what is pasted on that page (databasePagePaste.ts).
const shown = new Map<string, Set<{ readonly current: RowsPasted }>>();

/** Has a database shown as its own page (`blockId`, null for one that isn't) take its rows pasted on the page. */
export function useRowsPasted(blockId: string | null, take: RowsPasted) {
  const latest = useRef(take);
  latest.current = take;
  useEffect(() => {
    if (!blockId) return;
    const takers = shown.get(blockId) ?? new Set();
    takers.add(latest);
    shown.set(blockId, takers);
    return () => {
      takers.delete(latest);
      if (!takers.size) shown.delete(blockId);
    };
  }, [blockId]);
}

/** Hands rows pasted on a database's own page to its view; whether it took them. */
export function pasteRowsInDatabase(blockId: string, rowIds: readonly string[]) {
  return [...shown.get(blockId) ?? []].some((take) => take.current(rowIds));
}
