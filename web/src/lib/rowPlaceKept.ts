import type { ContentGraph, GraphRow } from "@/contentGraph";
import { placesById } from "@/lib/rowsReplaced";

// A row written carries its place — where it sits among its database's rows
// and the row it sits under — with the values it changes. Left where the
// screen shows it, it is written as keeping its place (`keepsPlace`), and
// the server leaves it where it is now (content_graph_row_place.go): a value
// changed on a screen that hasn't heard of a move made elsewhere, or while
// offline and sent once back, doesn't put the row back where this screen last
// saw it (before, a status changed offline moved a row another tab
// had dragged to the top back to the bottom once it was sent). The mark goes
// only with the write: the rows shown never hold it, or a move made from
// one would be written as keeping its place.

/** The row as a write sends it: marked as keeping its place when it stands where the graph shows it. */
export function rowPlaceAsWritten(graph: Pick<ContentGraph, "rows">, row: GraphRow): GraphRow {
  const { keepsPlace: _mark, ...written } = row;
  const shown = graph.rows[rowPlace(graph.rows, row.id)];
  const kept = shown && shown.dataSourceId === row.dataSourceId && shown.position === row.position
    && (shown.subitemParentId ?? null) === (row.subitemParentId ?? null);
  return kept ? { ...written, keepsPlace: true } : written;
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

/** A row as the graph shows it: without the mark its write carried. */
export function rowAsShown<Row extends GraphRow>(row: Row): Row {
  if (!("keepsPlace" in row)) return row;
  const { keepsPlace: _mark, ...shown } = row;
  return shown as Row;
}

/** Two writes of one row waiting together: they keep its place only if both do; else the later's place is the move. */
export function rowWritesJoined(previous: GraphRow, next: GraphRow): GraphRow {
  const joined = { ...previous, ...next, values: { ...previous.values, ...next.values } };
  return previous.keepsPlace && next.keepsPlace ? joined : rowAsShown(joined);
}
