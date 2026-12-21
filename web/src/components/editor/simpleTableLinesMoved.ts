import { useLayoutEffect, useRef } from "react";
import type { ContentGraph, GraphBlock } from "@/contentGraph";
import { editorBlockById, editorBlockChildren } from "./editorBlockIndex";
import { localGraphSteps } from "./localGraphChanges";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { simpleTableListedColor } from "./simpleTableColumns";

// Each graph's tables' rows in their order, worked out once for its blocks (a
// graph's blocks are never changed in place once read; one pushed to while it
// is made is told by its length). A table read its rows out of the whole
// page's blocks each time it drew — after every letter typed in one of its
// cells — and found each next row by walking all those still left, as often
// again for each of this person's last changes when someone else moved a line
// of it.
const orderedByGraph = new WeakMap<readonly GraphBlock[], { length: number; tables: Map<string, readonly GraphBlock[]> }>();

/** A table's rows in their order: each after the row it names, or by their places where they don't name one another so. */
export function orderedTableRows(blocks: readonly GraphBlock[], tableId: string): readonly GraphBlock[] {
  let known = orderedByGraph.get(blocks);
  if (!known || known.length !== blocks.length) orderedByGraph.set(blocks, known = { length: blocks.length, tables: new Map() });
  let rows = known.tables.get(tableId);
  if (!rows) known.tables.set(tableId, rows = rowsInOrder(blocks, tableId));
  return rows;
}

function rowsInOrder(blocks: readonly GraphBlock[], tableId: string): readonly GraphBlock[] {
  const fallback = editorBlockChildren({ blocks } as ContentGraph, tableId).filter((candidate) => candidate.type === "table_row");
  const byId = new Map(fallback.map((row) => [row.id, row]));
  // Each row by the one it names as before it: two that name the same one stand in no single order.
  const next = new Map<string | null, GraphBlock>();
  for (const row of byId.values()) {
    if (next.has(row.afterId)) return fallback;
    next.set(row.afterId, row);
  }
  const ordered: GraphBlock[] = [];
  for (let row = next.get(null); row && ordered.length < byId.size; row = next.get(row.id)) ordered.push(row);
  return ordered.length === byId.size ? ordered : fallback;
}

type TableLines = { rows: readonly GraphBlock[]; width: number; colors: unknown };

/** Where the rows and columns of a table as it was stand in it now, by their places: -1 for one gone. */
export type TableLinesMoved = { row(at: number): number; column(at: number): number; lastRow: number; lastColumn: number };

const cellText = (row: GraphBlock, column: number) => {
  const cell = Array.isArray(row.content.cells) ? row.content.cells[column] : undefined;
  return Array.isArray(cell) ? cell.map((span) => String((span as { text?: unknown } | null)?.text ?? "")).join("") : "";
};

/**
 * Where each column went: a column has no name of its own, so it is known by
 * the words of its cells in the rows both tables have, and by its color. None
 * (null) where no column came, went or moved — a cell's words changed leave
 * every column where it stood.
 */
function columnsMoved(before: TableLines, now: TableLines): number[] | null {
  const were = new Map(before.rows.map((row) => [row.id, row]));
  const pairs = now.rows.flatMap((row) => { const was = were.get(row.id); return was ? [[was, row] as const] : []; });
  const texts = (row: GraphBlock, width: number) => Array.from({ length: width }, (_, column) => cellText(row, column));
  if (before.width === now.width) {
    // Moved, every row that reads otherwise holds the same words in another order.
    let moved = false;
    for (const [was, row] of pairs) {
      if (was.content.cells === row.content.cells) continue;
      const left = texts(was, before.width), right = texts(row, now.width);
      if (left.every((text, column) => text === right[column])) continue;
      if (JSON.stringify(left.sort()) !== JSON.stringify(right.sort())) return null;
      moved = true;
    }
    if (!moved) return null;
  }
  const names = (table: TableLines, side: 0 | 1) => Array.from({ length: table.width }, (_, column) =>
    JSON.stringify([simpleTableListedColor(table.colors, column), ...pairs.map((pair) => cellText(pair[side], column))]));
  const left = names(before, 0), right = names(now, 1);
  // The columns standing in the same order in both, then those taken to another place.
  const common = Array.from({ length: left.length + 1 }, () => new Uint8Array(right.length + 1));
  for (let was = left.length - 1; was >= 0; was -= 1) for (let at = right.length - 1; at >= 0; at -= 1) {
    common[was][at] = left[was] === right[at] ? common[was + 1][at + 1] + 1 : Math.max(common[was + 1][at], common[was][at + 1]);
  }
  const places = left.map(() => -1), taken = new Set<number>();
  for (let was = 0, at = 0; was < left.length && at < right.length;) {
    if (left[was] === right[at]) { places[was] = at; taken.add(at); was += 1; at += 1; }
    else if (common[was + 1][at] >= common[was][at + 1]) was += 1;
    else at += 1;
  }
  places.forEach((place, was) => {
    if (place >= 0) return;
    const to = right.findIndex((name, at) => name === left[was] && !taken.has(at));
    if (to >= 0) { places[was] = to; taken.add(to); }
  });
  // As many columns as before, each must be found again: words that only changed places within a row moved none.
  return before.width === now.width && places.includes(-1) ? null : places;
}

/** What came, went or moved between a table as it was and as it is; null where its rows and columns stand as they did. */
function linesMoved(before: TableLines, now: TableLines): TableLinesMoved | null {
  const still = before.rows.length === now.rows.length && before.rows.every((row, at) => row.id === now.rows[at].id);
  const columns = still && before.width === now.width && before.rows.every((row, at) => row === now.rows[at]) ? null : columnsMoved(before, now);
  if (still && !columns) return null;
  const places = new Map(now.rows.map((row, at) => [row.id, at]));
  return { row: (at) => places.get(before.rows[at]?.id) ?? -1, column: (at) => columns ? columns[at] ?? -1 : at,
    lastRow: now.rows.length - 1, lastColumn: now.width - 1 };
}

/**
 * Tells, as the table draws again, where its rows and columns went:
 * `onMoved(theirs, all)`. What is held in a table is held by its place — its
 * chosen cells, an open menu's line, a grip or a column's edge being dragged
 * — and a change of this person's own says itself what is held after it, on
 * which line. `theirs` is only what anyone else moved (another person,
 * another tab, an agent), and what is held goes with its own row and column
 * then: held on its line, the next Delete cleared the words that had come
 * under it, and an open menu's "삭제" took another row. `all` counts this
 * person's moves too, for the caret, which is in its own cell whoever moves
 * it. Either is null where nothing moved so.
 */
export function useSimpleTableLinesMoved({ adapter, block, rows, width }: {
  adapter: NativeEditorGraphAdapter; block: GraphBlock; rows: readonly GraphBlock[]; width: number;
}, onMoved: (theirs: TableLinesMoved | null, all: TableLinesMoved) => void) {
  const document = adapter.collaborationDocument;
  const drawn = useRef<TableLines | null>(null), seen = useRef(localGraphSteps(document).count);
  useLayoutEffect(() => {
    const now = { rows, width, colors: block.content.columnColors }, before = drawn.current;
    drawn.current = now;
    const all = before && linesMoved(before, now);
    if (!before || !all) return;
    const { count, steps } = localGraphSteps(document), fresh = count - seen.current;
    seen.current = count;
    const table = (graph: ContentGraph): TableLines => {
      const { content } = editorBlockById(graph, block.id) ?? { content: {} as Record<string, unknown> };
      return { rows: orderedTableRows(graph.blocks, block.id), width: Number(content.tableWidth) || 1, colors: content.columnColors };
    };
    // This person's own moves since the last drawing, as each left the table. With no page document nobody else writes it.
    const own = fresh > 0 ? steps.slice(-fresh).filter((step) => linesMoved(table(step.before), table(step.after))).map((step) => table(step.after)) : [];
    const here = !document || own.some((after) => !linesMoved(after, now));
    onMoved(here ? null : linesMoved(own.at(-1) ?? before, now), all);
  });
}

// The places from one to another as they stand now, those gone left out, the way they ran; null where none is left or
// another's stand among them, which nothing done to them may reach.
function alongside(from: number, to: number, place: (at: number) => number): [number, number] | null {
  const now: number[] = [];
  for (let at = Math.min(from, to); at <= Math.max(from, to); at += 1) if (place(at) >= 0) now.push(place(at));
  const first = Math.min(...now), last = Math.max(...now);
  if (!now.length || last - first !== now.length - 1) return null;
  return from <= to ? [first, last] : [last, first];
}

type Cell = { row: number; column: number };

/** A cell where its row and column stand now, or null once either is gone. */
export function cellAfterMove(cell: Cell, moved: TableLinesMoved): Cell | null {
  const row = moved.row(cell.row), column = moved.column(cell.column);
  return row < 0 || column < 0 ? null : row === cell.row && column === cell.column ? cell : { row, column };
}

/** Chosen cells where their rows and columns stand now — a whole row or column through every line across it —, or null to let them go. */
export function cellsAfterMove<T extends { from: Cell; to: Cell; line?: "row" | "column" }>(range: T, moved: TableLinesMoved): T | null {
  const rows = range.line === "column" ? [0, moved.lastRow] : alongside(range.from.row, range.to.row, moved.row);
  const columns = range.line === "row" ? [0, moved.lastColumn] : alongside(range.from.column, range.to.column, moved.column);
  return rows && columns && { ...range, from: { row: rows[0], column: columns[0] }, to: { row: rows[1], column: columns[1] } };
}
