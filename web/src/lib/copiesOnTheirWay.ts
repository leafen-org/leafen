import { compareGraphOrder, type ContentGraph, type GraphOperation, type GraphRow } from "@/contentGraph";
import { tellPagesNotYetMade } from "@/lib/pagesNotYetMade";
import { itemsWithout } from "@/lib/rowsReplaced";

// Copies of database items drawn here at the press, the server still making
// them behind, each kept in the outbox meanwhile as a change of the page
// holding its database (rowCopyKept.ts), until it answers:
// - what asks the server about one goes once the server has made it, not
//   before (pagesNotYetMade.ts): its page opened, its page sent to the trash
//   from its menu;
// - a change of one — a write of the page's graph that changes or deletes it
//   (afterCopiesMade), a change by its row's own route: to the trash or out
//   of it, its values, its page's move (rowMadeHere.ts rowsMakingAhead and
//   pageRowMadeOn) — goes into the outbox as it is made, on the lane of the
//   copy's making, behind it: the making was handed in at the press
//   (rowCopyKept.ts), and the outbox takes changes in the order handed in.
//   One that waited for the making let those made after it by: a letter typed
//   in a copy and taken back at once stood again. Kept ahead of its making,
//   it held the page's kept writes, which the making waited for, and neither
//   went (a copy of a copy sent to the trash at once took the first copy
//   with it); held in the tab until the server made the copy, it went with
//   the tab at a reload (the copy sent to the trash came back);
// - the page read whole again meanwhile still shows it (withCopiesOnTheirWay),
//   unless a write here deleted it.

// Each copy on its way, as drawn; null once a write here deleted it.
const waiting = new Map<string, GraphRow | null>();
// The page whose lane keeps each copy's making, once it was handed to the outbox (keepRowCopy).
const keptOn = new Map<string, string>();
const listeners = new Set<() => void>();
const announce = () => { for (const listener of [...listeners]) listener(); };
tellPagesNotYetMade({
  has: (rowId) => waiting.has(rowId),
  ready: () => Promise.resolve(),
  subscribe(listener) {
    listeners.add(listener);
    return () => { listeners.delete(listener); };
  },
});

/** The copies are on their way, as drawn; what it gives says those the server made, or won't (all, by default). */
export function copiesOnTheirWay(rows: readonly GraphRow[]) {
  for (const row of rows) waiting.set(row.id, row);
  announce();
  return (answered: Iterable<string> = rows.map(({ id }) => id)) => copiesAnswered(answered);
}

/** The server made the copies, or won't: they are no longer on their way. */
export function copiesAnswered(rowIds: Iterable<string>) {
  let changed = false;
  for (const rowId of rowIds) {
    changed = waiting.delete(rowId) || changed;
    keptOn.delete(rowId);
  }
  if (changed) announce();
}

/** Whether the row is a copy drawn here whose making the server hasn't answered yet. */
export const copyOnItsWay = (rowId: string) => waiting.has(rowId);

/** The copies' making was handed to the outbox, on `pageId`'s lane: what is done to them from now goes there, behind it. */
export function copiesKept(rows: Iterable<Pick<GraphRow, "id">>, pageId: string) {
  for (const { id } of rows) if (waiting.has(id)) keptOn.set(id, pageId);
}

/** The page whose lane keeps a copy on its way's making. */
export const copyKeptOn = (rowId: string) => keptOn.get(rowId);

/** Settles once the server answered the making of a copy on its way, made or not; at once for any other row. */
export function whenCopyAnswered(rowId: string): Promise<void> {
  if (!waiting.has(rowId)) return Promise.resolve();
  return new Promise((resolve) => {
    const answered = () => {
      if (waiting.has(rowId)) return;
      listeners.delete(answered);
      resolve();
    };
    listeners.add(answered);
  });
}

/** The graph with the copies on their way it doesn't hold, where it draws their databases. */
export function withCopiesOnTheirWay(graph: ContentGraph): ContentGraph {
  if (!waiting.size) return graph;
  const held = new Set(graph.rows.map(({ id }) => id));
  const back = [...waiting.values()].filter((row): row is GraphRow => row !== null && !held.has(row.id)
    && graph.dataSources.some((source) => source.id === row.dataSourceId));
  // Put in as a splice of the rows shown (lib/rowsReplaced.ts), so what the
  // views work out of their rows is worked out for the copies alone.
  return back.length ? { ...graph, rows: itemsWithout(graph.rows, () => false, back, (row, other) => compareGraphOrder(row, other) < 0) } : graph;
}

/**
 * What writes that change or delete copies on their way wait for, those
 * deleted no longer drawn: nothing (null) where the outbox has the copies'
 * making, as it has at the press that copied them, or where the writes touch
 * none. So they take their place in the outbox's line in the same turn —
 * what they show next (saveShownAtOnce) isn't yet the graph they are made
 * against. Without an outbox, till the server answered the making.
 */
export function afterCopiesMade(operations: readonly GraphOperation[]): Promise<void> | null {
  if (!waiting.size) return null;
  const rowIds = operations.flatMap((operation) => {
    if (operation.kind === "upsertRow") return [operation.row.id];
    if (operation.kind !== "deleteRow" || !operation.rowDeletion) return [];
    if (waiting.has(operation.rowDeletion.id)) waiting.set(operation.rowDeletion.id, null);
    return [operation.rowDeletion.id];
  }).filter((rowId) => waiting.has(rowId) && !keptOn.has(rowId));
  if (!rowIds.length) return null;
  return Promise.all(rowIds.map(whenCopyAnswered)).then(() => undefined);
}
