import { createContext, useRef, useState } from "react";
import type { GraphRow } from "@/contentGraph";

/**
 * The row as the rows its table is drawn from hold it, whatever its view's
 * filter keeps: none for a row trashed, archived or deleted
 * (useHeldCellEditor, linesMoved.ts). Null where the table has no such list.
 */
export type HeldRowSource = (rowId: string) => GraphRow | undefined;
export const HeldRowSourceContext = createContext<HeldRowSource | null>(null);

/** The rows a view is drawn from, before its filter, as the source its rows' editors are held by: the same function for each reading of them. */
export function useHeldRowSource(rows: readonly GraphRow[]): HeldRowSource {
  const now = useRef(rows);
  now.current = rows;
  const [source] = useState<HeldRowSource>(() => (rowId: string) => heldRowIn(now.current, rowId));
  return source;
}

// Each list of rows by ID, made the first time a row is looked up in it (one
// pushed to since is told by its length): a table's lines compared after a
// large trash or paste looked each changed row up through all the rows the
// table is drawn from.
const byIdOf = new WeakMap<readonly GraphRow[], { length: number; byId: Map<string, GraphRow> }>();

/** The row of this ID among rows, the first where one stands twice, as a search through them finds. */
export function heldRowIn(rows: readonly GraphRow[], rowId: string): GraphRow | undefined {
  let known = byIdOf.get(rows);
  if (!known || known.length !== rows.length) {
    const byId = new Map<string, GraphRow>();
    for (const row of rows) if (!byId.has(row.id)) byId.set(row.id, row);
    byIdOf.set(rows, known = { length: rows.length, byId });
  }
  return known.byId.get(rowId);
}
