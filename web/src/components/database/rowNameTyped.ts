import { createContext, useContext, useEffect, useMemo, useRef, useState } from "react";
import type { GraphProperty, GraphRow } from "@/contentGraph";
import type { NativeTableProductAdapter } from "@/lib/nativeTableProductAdapter";

/**
 * Writes a row's name as it is typed in a view's own field: a card's, a list
 * row's, a timeline bar's, a card's being made. It goes as a table's title
 * cell does — kept on this device at each key and saved once the typing
 * pauses or ends (lib/rowValuesTyped.ts) — so a page reloaded, left or
 * closed before Enter keeps the name. Answers whether it was written: a row
 * just made may not be among the view's yet.
 */
export const RowNameWriterContext = createContext<((rowId: string, name: string) => boolean) | null>(null);

/** The writer a database's view gives its cards, over its rows as they are then. */
export function useRowNameWriter(rows: readonly GraphRow[], properties: readonly GraphProperty[], adapter: NativeTableProductAdapter | undefined) {
  const latest = useRef({ rows, properties, adapter });
  latest.current = { rows, properties, adapter };
  return useMemo(() => (rowId: string, name: string) => {
    const { rows: shown, properties: known, adapter: writer } = latest.current;
    const row = shown.find(({ id }) => id === rowId);
    const title = row && known.find((property) => property.type === "title" && property.dataSourceId === row.dataSourceId);
    if (!row || !title || !writer) return false;
    void writer.commitRows([{ ...row, values: { ...row.values, [title.id]: { type: "title", value: name } } }], () => true, true);
    return true;
  }, []);
}

/**
 * A field a row's name is typed in: each change goes to the view's writer,
 * one an input method composes as its composition ends, or as the field or
 * its page goes. A card whose row is still being made keeps its name until
 * the row is among the view's.
 */
export function useRowNameTyped(rowId: string | undefined) {
  const write = useContext(RowNameWriterContext);
  const latest = useRef({ rowId, write });
  latest.current = { rowId, write };
  const [field] = useState(() => {
    let waiting: string | null = null, composing = false;
    const flush = () => {
      const { rowId: id, write: to } = latest.current;
      if (waiting !== null && id && to?.(id, waiting)) waiting = null;
    };
    const settle = () => { if (!composing) flush(); };
    return {
      flush,
      settle,
      typed(name: string, composes = false) {
        waiting = name;
        composing = composes;
        settle();
      },
    };
  });
  // Drawn again as its row comes, what waited for it goes.
  useEffect(() => field.settle());
  useEffect(() => {
    const hidden = () => { if (document.visibilityState === "hidden") field.flush(); };
    window.addEventListener("pagehide", field.flush);
    document.addEventListener("visibilitychange", hidden);
    return () => {
      window.removeEventListener("pagehide", field.flush);
      document.removeEventListener("visibilitychange", hidden);
      field.flush();
    };
  }, [field]);
  return field;
}
