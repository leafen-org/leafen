import type { GraphProperty, GraphRow, GraphRowValue } from "@/contentGraph";
import { withoutThreadMarks } from "@/lib/clipboardServer";
import type { TextSpan } from "@/lib/types";
import type { PropertyValueReadContext } from "./PropValue";
import { tableClipboardEntry } from "./tableClipboardModel";
import type { PastedNames } from "./pasteNamesAsked";
import { cellFills } from "./tableCellKeys";
import { pastedLines, tableCellsClipboard } from "./tablePasteWrite";

/** A cell and the value it is given. */
export type FilledCell = { row: GraphRow; property: GraphProperty; value: GraphRowValue | null };

/**
 * The values ⌘D and ⌘R give a range's cells (useTableCellRange), a table's and
 * a timeline's table's alike: ⌘D its first row's, each to the cells under it,
 * as the chosen cell's corner dot pulled over them does; ⌘R its first
 * column's, each to the cells beside it, read there as a paste of it is
 * (tablePasteWrite.ts) but where that column holds the same kind of value.
 * A cell its reader may not write is passed over (`writable`), and a value the
 * reader is not shown is given to none. A text's words go without the comments
 * and the suggested edits on them, which stay with the cell they were left on.
 */
export function filledCells({ rows, properties, way, writable, databaseId, context, names }: {
  rows: readonly GraphRow[];
  properties: readonly GraphProperty[];
  way: "down" | "right";
  writable(row: GraphRow, property: GraphProperty): boolean;
  databaseId: string;
  context?: PropertyValueReadContext;
  names?: PastedNames;
}): FilledCell[] {
  if (way === "down") return properties.flatMap((property) => filledDown(rows[0], rows.slice(1), property, writable));
  const [from, ...beside] = properties, given = rows.filter((row) => shown(row, from));
  if (!beside.length || !given.length) return [];
  const copy = tableCellsClipboard(databaseId, given, [from], context);
  const read = pastedLines({ lines: copy.values.map(([text]) => beside.map(() => text)), from: (line) => [line, 0], entry: tableClipboardEntry(copy) },
    beside, context?.pagesById ?? {}, names);
  return given.flatMap((row, line) => beside.flatMap((property) => {
    if (!cellFills(property.type) || !writable(row, property)) return [];
    const value = sameKind(from, property) ? carried(row, from) : read[line][property.id];
    return value === undefined ? [] : [{ row, property, value }];
  }));
}

/** A row's value given to others in its column: by ⌘D and by the corner dot. */
export function filledDown(from: GraphRow | undefined, rows: readonly GraphRow[], property: GraphProperty,
  writable: (row: GraphRow, property: GraphProperty) => boolean): FilledCell[] {
  if (!from || !cellFills(property.type) || !shown(from, property)) return [];
  const value = carried(from, property);
  return rows.flatMap((row) => writable(row, property) ? [{ row, property, value }] : []);
}

function shown(row: GraphRow, property: GraphProperty) {
  return !row.hiddenValues?.includes(property.id);
}

function carried(row: GraphRow, property: GraphProperty): GraphRowValue | null {
  const value = row.values[property.id] ?? null;
  return value && Array.isArray(value.spans) ? { ...value, spans: withoutThreadMarks(value.spans as TextSpan[]) } : value;
}

/** Whether a value of one column stands as it is in another: options and a relation's pages are their own column's. */
function sameKind(from: GraphProperty, to: GraphProperty) {
  if (from.type !== to.type || ["select", "status", "multi_select"].includes(from.type)) return false;
  const pages = (property: GraphProperty) => (property.config as { relationDatabaseId?: string } | undefined)?.relationDatabaseId ?? property.dataSourceId;
  return from.type !== "relation" || pages(from) === pages(to);
}
