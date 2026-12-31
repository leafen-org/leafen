import type { GraphDataSource, GraphRow, GraphView } from "@/contentGraph";
import type { NativeTableProductAdapter } from "@/lib/nativeTableProductAdapter";
import type { RowPutIn } from "@/lib/nativeTableRowsPasted";
import { chooseStepRows } from "@/lib/stepRowChoice";
import { chosenRowsPlace } from "./chosenRowsPlace";

/**
 * Puts what was pasted on a database's own page in as its rows, and chooses
 * them: below the last of those chosen in its view, in the order they were
 * copied, or last with none chosen. Lines of a page go last, from the top
 * down. Copies of the database's own rows are made as "복제" makes them
 * (nativeTableRowCopies.ts); the rest come as nativeTableRowsPasted.ts says.
 */
export async function putPastedRowsIn(table: NativeTableProductAdapter, source: GraphDataSource, rows: readonly GraphRow[], view: GraphView, pasted: readonly RowPutIn[]) {
  const here = new Set(rows.map(({ id }) => id)), { rowIds: chosen, place } = chosenRowsPlace();
  // A row cut, pasted once already or back since, stands here: pasted again, a copy of it comes.
  const things = pasted.map((thing) => thing.kind === "cut" && here.has(thing.pageId) ? { ...thing, kind: "copy" as const } : thing);
  const own = things.flatMap((thing) => thing.kind === "copy" && here.has(thing.pageId) ? [thing.pageId] : []);
  const at = place && !things.some(({ kind }) => kind === "line") ? { ...place, pasted: true } : "last";
  const made = own.length === things.length ? await table.duplicateRows(own, () => true, view, at)
    : await table.putRowsIn?.(source, things, view, at, chosen) ?? [];
  if (made.length) chooseStepRows(made, true);
}
