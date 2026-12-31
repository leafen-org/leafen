import { useEffect, useRef } from "react";
import type { RowPutIn } from "@/lib/nativeTableRowsPasted";

/** Takes what is pasted as the database's rows; false where none can be made. */
type RowsPasted = (rows: readonly RowPutIn[]) => boolean;

// By its block, the database shown as its own page, which takes what is pasted on that page (databasePagePaste.ts).
const shown = new Map<string, Set<{ readonly current: RowsPasted }>>();

/** Has a database shown as its own page (`blockId`, null for one that isn't) take what is pasted on the page as its rows. */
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

/** Hands what is pasted on a database's own page to its view; whether it took it. */
export function pasteRowsInDatabase(blockId: string, rows: readonly RowPutIn[]) {
  return [...shown.get(blockId) ?? []].some((take) => take.current(rows));
}
