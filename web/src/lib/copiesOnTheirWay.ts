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
//   of it, its values, its page's move (whenCopyKept, rowMadeHere.ts
//   whenRowSaved and pageRowMadeOn) — goes into the outbox once the copy's
//   making is on its way there, on its lane, behind it: the store takes them
//   in the order asked, and waiting for the making to land kept a trash
//   pressed at once off the device a moment more. Kept ahead of its making,
//   it held the page's kept writes, which the making waited for, and neither
//   went (a copy of a copy sent to the trash at once took the first copy
//   with it); held in the tab until the server made the copy, it went with
//   the tab at a reload (the copy sent to the trash came back);
// - the page read whole again meanwhile still shows it (withCopiesOnTheirWay),
//   unless a write here deleted it.

// Each copy on its way, as drawn; null once a write here deleted it.
const waiting = new Map<string, GraphRow | null>();
// The lane each copy's making is kept on, and when it went on its way there (keepRowCopy).
const keptOn = new Map<string, { pageId: string; kept: Promise<void> }>();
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
  return (answered: Iterable<string> = rows.map(({ id }) => id)) => {
    let changed = false;
    for (const rowId of answered) {
      changed = waiting.delete(rowId) || changed;
      keptOn.delete(rowId);
    }
    if (changed) announce();
  };
}

/** Whether the row is a copy drawn here whose making the server hasn't answered yet. */
export const copyOnItsWay = (rowId: string) => waiting.has(rowId);

/** The copies' making is on its way into `pageId`'s lane once `kept` settles: what is done to them goes there, behind it. */
export function copiesKept(rowIds: Iterable<string>, pageId: string, kept: Promise<void>) {
  for (const rowId of rowIds) if (waiting.has(rowId)) keptOn.set(rowId, { pageId, kept });
}

/** The page whose lane keeps a copy on its way's making. */
export const copyKeptOn = (rowId: string) => keptOn.get(rowId)?.pageId;

/**
 * Settles once a copy on its way's making is on its way into the outbox, or,
 * made with nothing kept (no outbox here), once the server answered it; at
 * once for any other row.
 */
export function whenCopyKept(rowId: string): Promise<void> {
  return keptOn.get(rowId)?.kept ?? whenCopyAnswered(rowId);
}

/** Settles once the server answered the making of a copy on its way, made or not; at once for any other row. */
function whenCopyAnswered(rowId: string): Promise<void> {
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
 * Settles once the making of the copies on their way the writes change or
 * delete is kept (whenCopyKept), those deleted no longer drawn; null when
 * they touch none, so a write that waits for nothing goes in the same turn —
 * what it shows next (saveShownAtOnce) isn't yet the graph it is made against.
 */
export function afterCopiesMade(operations: readonly GraphOperation[]): Promise<void> | null {
  if (!waiting.size) return null;
  const rowIds = operations.flatMap((operation) => {
    if (operation.kind === "upsertRow") return [operation.row.id];
    if (operation.kind !== "deleteRow" || !operation.rowDeletion) return [];
    if (waiting.has(operation.rowDeletion.id)) waiting.set(operation.rowDeletion.id, null);
    return [operation.rowDeletion.id];
  }).filter((rowId) => waiting.has(rowId));
  if (!rowIds.length) return null;
  return Promise.all(rowIds.map(whenCopyKept)).then(() => undefined);
}
