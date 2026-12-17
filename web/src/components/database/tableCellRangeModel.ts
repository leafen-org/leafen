import type { TablePart } from "./tableInteractionModel";

export type CellPoint = { row: number; column: number };
/** The cells a range covers: its rows' lines in order, and its columns, both ends in. */
export type RangeCells = { rows: readonly number[]; left: number; right: number };

type NamedPoint = { line: string; column: string };
/**
 * A range of a table's cells by its rows' lines (viewGroupLines.ts) and its
 * columns' properties: from the chosen cell (`anchor`) to its other end, the
 * lines between them its rows — or `rows` alone, once someone else's change put
 * other rows among them or scattered them. `coming` are a paste's rows past the
 * table part's last line, still to be made; `columns` the properties it covers.
 */
export type CellRange = { anchor: NamedPoint; focus: NamedPoint; columns: string; coming: number; rows: ReadonlySet<string> | null };

function columnsBetween(columns: readonly string[], left: number, right: number) {
  return columns.slice(Math.min(left, right), Math.max(left, right) + 1).join("\n");
}

/** The range from one cell to another as the table now stands; the other end may be past its last line (`coming`). */
export function rangeOf(anchor: CellPoint, focus: CellPoint, lines: readonly string[], columns: readonly string[]): CellRange | null {
  const last = Math.min(focus.row, lines.length - 1);
  const from = { line: lines[anchor.row], column: columns[anchor.column] }, to = { line: lines[last], column: columns[focus.column] };
  if ([from.line, from.column, to.line, to.column].includes(undefined as unknown as string)) return null;
  return { anchor: from, focus: to, columns: columnsBetween(columns, anchor.column, focus.column), coming: focus.row - last, rows: null };
}

/**
 * The cells the range covers where its rows and columns now stand, within the
 * part of the table its chosen cell stands in; none for a single cell, which
 * is the chosen cell's own, nor once its columns aren't those it was made of.
 * `whole`: every line between its first and its last is its own.
 */
export function rangeCells(range: CellRange, lines: readonly string[], columns: readonly string[], partOf: (line: number) => TablePart)
  : (RangeCells & { anchor: CellPoint; focus: CellPoint; whole: boolean }) | null {
  const anchor = { row: lines.indexOf(range.anchor.line), column: columns.indexOf(range.anchor.column) };
  const focus = { row: lines.indexOf(range.focus.line), column: columns.indexOf(range.focus.column) };
  if (anchor.row < 0 || focus.row < 0 || anchor.column < 0 || focus.column < 0 || columnsBetween(columns, anchor.column, focus.column) !== range.columns) return null;
  focus.row += range.coming;
  const left = Math.min(anchor.column, focus.column), right = Math.max(anchor.column, focus.column);
  const part = partOf(anchor.row), rows: number[] = [];
  if (range.rows) {
    for (let row = part.first; row < part.end; row += 1) if (range.rows.has(lines[row])) rows.push(row);
  } else {
    const bottom = Math.min(Math.max(anchor.row, focus.row), part.end - 1);
    for (let row = Math.max(Math.min(anchor.row, focus.row), part.first); row <= bottom; row += 1) rows.push(row);
  }
  if (!rows.length || (rows.length === 1 && left === right)) return null;
  return { rows, left, right, anchor, focus, whole: rows[rows.length - 1] - rows[0] === rows.length - 1 };
}

/**
 * The range once the table's lines moved from `before` to `lines`. By this
 * person's own change (`here`) it stays on its lines, other rows standing on
 * them now, and takes in a paste's rows as they come; by anyone else's it
 * keeps its rows wherever they now stand, those gone left out, and goes with
 * its chosen cell's.
 */
export function rangeAfterMove(range: CellRange, before: readonly string[], lines: readonly string[], here: boolean): CellRange | null {
  const from = before.indexOf(range.anchor.line), to = before.indexOf(range.focus.line);
  if (from < 0 || to < 0 || !lines.length) return null;
  if (here) {
    const row = to + range.coming, last = Math.min(row, lines.length - 1), anchor = Math.min(from, lines.length - 1);
    const rows = range.rows && new Set(before.flatMap((line, at) => range.rows!.has(line) && at < lines.length ? [lines[at]] : []));
    return { ...range, anchor: { ...range.anchor, line: lines[anchor] }, focus: { ...range.focus, line: lines[last] }, coming: row - last, rows };
  }
  const covered = range.rows ?? new Set(before.slice(Math.min(from, to), Math.max(from, to) + 1));
  const kept = lines.flatMap((line, row) => covered.has(line) ? [row] : []), anchor = lines.indexOf(range.anchor.line);
  if (anchor < 0) return null;
  // Its other end gone, the last of its rows on that side stands for it.
  let focus = lines.indexOf(range.focus.line);
  if (focus < 0) focus = to > from ? Math.max(anchor, kept[kept.length - 1]) : Math.min(anchor, kept[0]);
  const whole = kept.length === Math.abs(focus - anchor) + 1 && kept[kept.length - 1] - kept[0] === kept.length - 1;
  return { ...range, focus: { ...range.focus, line: lines[focus] }, rows: whole ? null : new Set(kept.map((row) => lines[row])) };
}
