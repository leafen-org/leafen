import type { ContentGraph, GraphRow } from "@/contentGraph";
import { placesById } from "@/lib/rowsReplaced";

// A row written carries its place — where it sits among its database's rows
// and the row it sits under — with the values it changes. Left where the
// screen shows it, it is written as keeping its place (`keepsPlace`), and
// the server leaves it where it is now (content_graph_row_place.go): a value
// changed on a screen that hasn't heard of a move made elsewhere, or while
// offline and sent once back, doesn't put the row back where this screen last
// saw it (before, a status changed offline moved a row another tab
// had dragged to the top back to the bottom once it was sent). A row the
// screen shows, moved or not, is written as one that exists (`existing`): one
// deleted for good elsewhere since is refused as not found, and the table
// reads its rows again, rather than made again by the write with only the
// values it changes. The marks go only with the write: the rows shown never
// hold them, or a move made from one would be written as keeping its place,
// and a copy made from one as a row that exists.

/** The row as a write sends it: one that exists when the graph shows it, and as keeping its place when it stands where the graph shows it. */
export function rowPlaceAsWritten(graph: Pick<ContentGraph, "rows">, row: GraphRow): GraphRow {
  const written = rowAsShown(row);
  const shown = graph.rows[rowPlace(graph.rows, row.id)];
  if (!shown) return written;
  const kept = shown.dataSourceId === row.dataSourceId && shown.position === row.position
    && (shown.subitemParentId ?? null) === (row.subitemParentId ?? null);
  return kept ? { ...written, existing: true, keepsPlace: true } : { ...written, existing: true };
}

/**
 * A row's place in `rows` by its ID (-1 when it isn't there), through the
 * places kept for the list and those it was made from (lib/rowsReplaced.ts):
 * a letter typed in a cell of a database of 50,000 rows doesn't go over
 * every row to find the one it changed.
 */
export function rowPlace(rows: readonly GraphRow[], id: string) {
  const at = placesById(rows, rowIdOf).get(id);
  if (at === undefined) return -1;
  return rows[at]?.id === id ? at : rows.findIndex((row) => row.id === id);
}

const rowIdOf = (row: GraphRow) => row.id;

/** A row as the graph shows it: without the marks its write carried. */
export function rowAsShown<Row extends GraphRow>(row: Row): Row {
  if (!("keepsPlace" in row) && !("existing" in row)) return row;
  const { keepsPlace: _kept, existing: _read, ...shown } = row;
  return shown as Row;
}

/**
 * Two writes of one row waiting together: they keep its place only if both
 * do, else the later's place is the move; and they write a row that exists
 * only if both do — one that makes it, and a change of it made before it
 * went, make it.
 */
export function rowWritesJoined(previous: GraphRow, next: GraphRow): GraphRow {
  const joined = { ...previous, ...next, values: { ...previous.values, ...next.values } };
  if (previous.keepsPlace && next.keepsPlace) return joined;
  const moved = rowAsShown(joined);
  return previous.existing && next.existing ? { ...moved, existing: true } : moved;
}
