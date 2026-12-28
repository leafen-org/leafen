import type { GraphProperty, GraphRow } from "@/contentGraph";
import { arrowAlongRow } from "@/lib/readingDirection";
import type { TextSpan } from "@/lib/types";
import { rowValuesLocked } from "./rowValuesLocked";

export type TableDropSide = "before" | "after";

export function moveTableIds(
  ids: readonly string[],
  movingIds: readonly string[],
  targetId: string,
  side: TableDropSide,
) {
  const moving = new Set(movingIds);
  const retained = ids.filter((id) => !moving.has(id));
  const target = retained.indexOf(targetId);
  const insertion = target < 0 ? retained.length : target + (side === "after" ? 1 : 0);
  retained.splice(insertion, 0, ...ids.filter((id) => moving.has(id)));
  return retained;
}

/**
 * How narrow a table column `width` wide drags: a checkbox to 32px, any other
 * to 100px, one already under that, as the API saves it, to 32px too, and one
 * under 32px no narrower than it is; none has a widest.
 */
export function tableColumnMinWidth(type: string | undefined, width: number) {
  return type !== "checkbox" && width >= 100 ? 100 : Math.min(32, width);
}

// The types whose values are a full date that may hold a time.
const DATE_TIME_COLUMNS = new Set(["date", "created_time", "last_edited_time"]);

/**
 * A table column's width nobody resized, which Home on its handle puts back:
 * the title 280, any other 200 — one holding dates 209, so its longest full
 * date and time in the bundled font ("2026년 10월 28일 오전 11:58", 192px at
 * 14px) fits its cell whole with 7px to spare.
 */
export function tableColumnUnresizedWidth(type: string | undefined) {
  return type === "title" ? 280 : type && DATE_TIME_COLUMNS.has(type) ? 209 : 200;
}

/** The width a column `from` wide, one nobody resized unless told, is given when it is dragged or keyed to `width`. */
export function resizeTableColumn(width: number, type: string | undefined, from = tableColumnUnresizedWidth(type)) {
  return Math.max(tableColumnMinWidth(type, from), Math.round(width));
}

/**
 * The cell a key moves a table's choice to, `key` along the reading order.
 * `wraps`, a chosen cell's own move: ← and → go on across rows — past a row's
 * last cell to the next row's first, before its first to the row before's
 * last — and stop at the table's first and last cells. A range being
 * stretched stops at the row's ends. `first` and `rows` bound the lines the
 * keys go over: from `first` to before `rows` (a grouped table's group,
 * tablePart).
 */
export function nextTableCell({
  row,
  column,
  rows,
  columns,
  key,
  wraps = false,
  first = 0,
}: {
  row: number;
  column: number;
  rows: number;
  columns: number;
  key: TableArrow;
  wraps?: boolean;
  first?: number;
}) {
  const delta = key === "ArrowDown" ? [1, 0]
    : key === "ArrowUp" ? [-1, 0]
      : key === "ArrowRight" ? [0, 1] : [0, -1];
  if (wraps && delta[1] !== 0) {
    const at = row * columns + column + delta[1];
    return at < first * columns || at >= rows * columns ? { row, column } : { row: Math.floor(at / columns), column: at % columns };
  }
  return {
    row: Math.max(first, Math.min(rows - 1, row + delta[0])),
    column: Math.max(0, Math.min(columns - 1, column + delta[1])),
  };
}

export type TableArrow = "ArrowDown" | "ArrowLeft" | "ArrowRight" | "ArrowUp";
const TABLE_ARROWS = new Set<string>(["ArrowDown", "ArrowLeft", "ArrowRight", "ArrowUp"]);

/** The lines of a part of a table: from `first` to before `end`. */
export type TablePart = { first: number; end: number };

/**
 * The lines of the part of a table `line` stands in, `starts` the first line of each part in order: a grouped table's
 * group, each its own table to a chosen cell's keys — and to the rest a cell does to the lines around it: Enter leaving a
 * title's or a text's editor on a group's last row keeps its own cell (keepCellChosen), a range stretched by Shift and
 * the arrows, by the pointer pressed on a cell or by the chosen cell's corner dot stays in the group, and a paste of more
 * lines than the group has left fills its rows and makes the rest new rows in it (tableCellPaste.ts).
 */
export function tablePart(starts: readonly number[], line: number, lines: number): TablePart {
  let first = 0, end = lines;
  for (const start of starts) {
    if (start > line) { end = start; break; }
    first = start;
  }
  return { first, end };
}

/**
 * Where a key moves a table's chosen cell, the one rule a table's and a
 * timeline's table follow: an arrow by the reading direction — ← and →
 * going on across rows (nextTableCell `wraps`) — and Tab, which the chosen
 * cell alone hands on (tabChoosesNextCell), the cell after it in reading
 * order, each within the cell's part of the table (tablePart). Its own
 * place where it stays, the key still the cell's: the page doesn't roll
 * for an arrow at the end of a group. Null for a key not its own.
 */
export function chosenCellAfterKey(key: string, element: Element, at: { row: number; column: number }, columns: number, part: TablePart) {
  const step = key === "Tab" ? "ArrowRight" : arrowAlongRow(key, element);
  if (!TABLE_ARROWS.has(step)) return null;
  const next = nextTableCell({ ...at, columns, wraps: true, first: part.first, rows: part.end, key: step as TableArrow });
  return { ...next, moved: next.row !== at.row || next.column !== at.column };
}

export function selectedRowMutation(rowIds: readonly string[], kind: "delete" | "duplicate") {
  return { kind, rowIds: [...new Set(rowIds)].sort() };
}

export function tableInsertionNeighbours<Row extends { id: string }>(
  rows: readonly Row[],
  movingIds: readonly string[],
  targetId: string,
  side: TableDropSide,
) {
  const order = moveTableIds(rows.map((row) => row.id), movingIds, targetId, side);
  const moved = new Set(movingIds);
  const first = order.findIndex((id) => moved.has(id));
  let last = first;
  while (last + 1 < order.length && moved.has(order[last + 1])) last += 1;
  return {
    beforeId: first > 0 ? order[first - 1] : null,
    afterId: last >= 0 && last + 1 < order.length ? order[last + 1] : null,
  };
}

/**
 * A value the selection bar sets for every selected row, from the change made
 * in the row it shows. A list (tags, people, relations) changes in each row
 * as it changed there: what was added is added, what was taken away goes, and
 * each row keeps the rest of its own. Any other value replaces each row's.
 */
export function selectedRowsCellValue(shown: unknown, next: unknown, current: unknown): unknown {
  if (!Array.isArray(next)) return next;
  const key = (item: unknown) => typeof item === "string" ? item : JSON.stringify(item);
  const before = new Set((Array.isArray(shown) ? shown : []).map(key));
  const after = new Set(next.map(key));
  const kept = (Array.isArray(current) ? current : []).filter((item) => !before.has(key(item)) || after.has(key(item)));
  const keptKeys = new Set(kept.map(key));
  return [...kept, ...next.filter((item) => !before.has(key(item)) && !keptKeys.has(key(item)))];
}

/** Rows chosen together with a property set on each, one with its values locked left out. */
export function selectedRowsWithValue(rows: readonly GraphRow[], property: GraphProperty, value: unknown, spans?: TextSpan[]): GraphRow[] {
  const shown = rows[0]?.values[property.id]?.value;
  return rows.filter((row) => !rowValuesLocked(row)).map((row) => ({ ...row, values: { ...row.values,
    [property.id]: { type: property.type, value: selectedRowsCellValue(shown, value, row.values[property.id]?.value), ...(spans?.length ? { spans } : {}) } } }));
}

/**
 * A sticking cell's style takes where its table's cells stick from its row,
 * which is not inherited (DatabaseTableChrome --table-frozen-zone): its
 * frozen cells, row controls and freeze edge.
 */
export const stickyPad = { ["--table-frozen-zone" as string]: "inherit" } as const;

/**
 * Where a row's controls stand among its cells: over them, as they stand
 * when the row scrolls sideways under them, and over its frozen cells. Drawn
 * in its cells' turn, each row's sticking controls had every cell after them
 * put in a layer of its own, laid out again at each frame.
 */
export function rowGutterZ(frozen: number) {
  return frozen > 0 ? 2 : 1;
}
