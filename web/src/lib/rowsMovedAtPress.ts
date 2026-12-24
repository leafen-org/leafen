import { compareGraphOrder, type ContentGraph, type GraphOperation, type GraphProperty, type GraphRow } from "@/contentGraph";
import { graphPositionBetween } from "@/lib/graphPosition";
import type { PageGraphStore } from "@/lib/pageGraphStore";
import { itemsWithout } from "@/lib/rowsReplaced";
import { holdRowsShown, withoutRowsWhereDrawn, withRowsAsDrawn } from "@/lib/rowsShownAtPress";

// Rows moved into another database that the open page draws too stand there from the press, as the server puts them
// (database_row_page_move.go): after its last row, with the values its own properties of the same names and types take.
// What the move adds there — a property, an option — comes with the page read once the server moved them. Left out of
// both databases meanwhile, a row was nowhere on the page for the length of its way to the server and back.

const nameOf = (name: string) => name.trim().toLocaleLowerCase();
/** Made by the server for each row, or a link whose other end it writes: they come with the page read again. */
const SERVERS_OWN = new Set(["relation", "rollup", "formula", "button", "unique_id", "created_time", "last_edited_time", "created_by", "last_edited_by",
  "last_visited_time", "location"]);

type Option = { id?: string; name?: string };
const optionsOf = (property: GraphProperty): Option[] => (Array.isArray(property.config?.options) ? property.config.options as Option[] : []);

/** A value as the property it goes to holds it; undefined where only the server can say. */
function valueThere(value: unknown, from: GraphProperty, to: GraphProperty): unknown {
  if (!["select", "status", "multi_select"].includes(from.type)) return value;
  const names = new Map(optionsOf(from).map(({ id, name }) => [id, nameOf(name ?? "")]));
  const there = (id: unknown) => optionsOf(to).find(({ name }) => names.has(id as string) && nameOf(name ?? "") === names.get(id as string))?.id;
  if (!Array.isArray(value)) return there(value);
  const ids = value.map(there);
  return ids.includes(undefined) ? undefined : ids;
}

function valuesThere(row: GraphRow, from: readonly GraphProperty[], to: readonly GraphProperty[]): GraphRow["values"] {
  const values: GraphRow["values"] = {}, taken = new Set<string>();
  for (const property of from) {
    const cell = row.values[property.id];
    if (!cell || SERVERS_OWN.has(property.type)) continue;
    const target = to.find((other) => !taken.has(other.id) && other.type === property.type
      && (other.type === "title" || nameOf(other.name) === nameOf(property.name)));
    if (!target) continue;
    taken.add(target.id);
    const value = valueThere(cell.value, property, target);
    if (value !== undefined) values[target.id] = { ...cell, value };
  }
  return values;
}

const inOrder = (row: GraphRow, other: GraphRow) => compareGraphOrder(row, other) < 0;

/**
 * Rows as they stand in the database they go to, by a graph that draws it;
 * none where it doesn't. The rows' own properties are read from the graph,
 * which draws the database they leave.
 */
function rowsThere(graph: ContentGraph, rows: readonly GraphRow[], dataSourceId: string, position?: string): GraphRow[] {
  const to = graph.properties.filter((property) => property.dataSourceId === dataSourceId);
  if (!to.some(({ type }) => type === "title")) return [];
  const moving = new Set(rows.map(({ id }) => id));
  let last = graph.rows.reduce<string | undefined>((end, row) => (
    row.dataSourceId === dataSourceId && !moving.has(row.id) && (end === undefined || row.position > end) ? row.position : end), undefined);
  return rows.map((row, index) => {
    const at = index === 0 && position ? position : graphPositionBetween(last, undefined);
    if (index > 0 || !position) last = at;
    return { ...row, dataSourceId, position: at,
      values: valuesThere(row, graph.properties.filter((property) => property.dataSourceId === row.dataSourceId), to) };
  });
}

/** The graph with the rows, where they were drawn, in the database they go to instead; one already there stays as it is. */
function withRowsMoved(drawn: readonly GraphRow[], dataSourceId: string, position?: string) {
  const from = new Map(drawn.map((row) => [row.id, row.dataSourceId]));
  return (graph: ContentGraph): ContentGraph => {
    const elsewhere = new Set(graph.rows.flatMap((row) => from.has(row.id) && row.dataSourceId !== from.get(row.id) ? [row.id] : []));
    const coming = rowsThere(graph, drawn.filter(({ id }) => !elsewhere.has(id)), dataSourceId, position);
    if (!coming.length) return withoutRowsWhereDrawn(drawn)(graph);
    return { ...graph, rows: itemsWithout(graph.rows, (row) => from.get(row.id) === row.dataSourceId, coming, inOrder) };
  };
}

/**
 * Rows as the open page drew them (rowsDrawn) shown moved into another
 * database, wherever the page draws either, from the press until the returned
 * release, as holdRowsShown (`atOnce` its own); released as refused, they are
 * as drawn before.
 */
export function holdRowsMoved(store: PageGraphStore | null, drawn: readonly GraphRow[], dataSourceId: string, { position, atOnce = false }: {
  position?: string; atOnce?: boolean;
} = {}) {
  const back = withRowsAsDrawn(drawn), left = withoutRowsWhereDrawn(drawn.map((row) => ({ ...row, dataSourceId })));
  return holdRowsShown(store, withRowsMoved(drawn, dataSourceId, position), (graph) => back(left(graph)), atOnce);
}

/**
 * What a move of rows kept for the server shows of them on the copies of the
 * page it is kept for (NativeRowMove `shown`), read once it is shown here: in
 * the database they went to where the open page draws it, else gone.
 */
export function rowsMovedShown(store: PageGraphStore | null, rowIds: readonly string[], dataSourceId?: string): GraphOperation[] {
  const ids = new Set(rowIds), there = dataSourceId ? store?.get().rows.filter((row) => ids.has(row.id) && row.dataSourceId === dataSourceId) ?? [] : [];
  for (const { id } of there) ids.delete(id);
  return [...[...ids].map((id): GraphOperation => ({ kind: "deleteRow", rowDeletion: { id } })), ...there.map((row): GraphOperation => ({ kind: "upsertRow", row }))];
}
