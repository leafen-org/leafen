// The cells the page's own data lines work on — Data › Randomize range, Trim
// whitespace, Cleanup suggestions, Column stats —: read as the line is
// pressed, from the sheet shown and only as far as it holds anything, and
// written back to that sheet and the cells they were read from. Only what
// changes is written, and what only moves is moved by the engine, never
// written again: a cell a formula elsewhere fills, text formatted in part, a
// reading and what was typed meanwhile stay as they are.
import { together, type Call } from "../engineCalls";
import { letters, place } from "./smartChips";

export type Engine = (command: string, params?: object) => Promise<unknown>;
export type Range = { from: [column: number, row: number]; to: [column: number, row: number] };
export type Cell = string | number | boolean | null | { error: string };
/** A sheet's cells within a range: as a person wrote them, a formula by its "=…", and what they show; and the sheet's merged cells. */
export type Cells = { sheet: string; range: Range; written: Cell[][]; shown: Cell[][]; merged: Range[] };

/** The most cells a line works on, and the engine reads at once: a range of more is refused, not done in part. */
const most = 1_000_000;
export class TooLarge extends Error {}

/** The range chosen, by its columns and rows, as a sheet's selection names it ("B2:D4"); its first part where it has several. */
export function rangeOf(selection: unknown): Range {
  const [first = "A1"] = String(selection ?? "A1").split(",");
  const [one, other = one] = first.trim().split(":");
  const whole = (name: string, end: boolean): [number, number] => {
    if (/^\$?\d+$/u.test(name)) return [end ? 16384 : 1, Number(name.replace("$", ""))];
    if (/^\$?[A-Z]+$/iu.test(name)) return place(`${name}${end ? 1048576 : 1}`);
    return place(name);
  };
  const [c1, r1] = whole(one, false);
  const [c2, r2] = whole(other, true);
  return { from: [Math.min(c1, c2), Math.min(r1, r2)], to: [Math.max(c1, c2), Math.max(r1, r2)] };
}
const a1 = (column: number, row: number) => `${letters(column)}${row}`;
export const named = ({ from, to }: Range) => `${a1(...from)}:${a1(...to)}`;
const overlap = (one: Range, other: Range): Range | null => {
  const from: [number, number] = [Math.max(one.from[0], other.from[0]), Math.max(one.from[1], other.from[1])];
  const to: [number, number] = [Math.min(one.to[0], other.to[0]), Math.min(one.to[1], other.to[1])];
  return from[0] > to[0] || from[1] > to[1] ? null : { from, to };
};

/** The sheet shown, as far as it holds anything, the range chosen in it, and its cells merged. */
export async function sheetShown(engine: Engine): Promise<{ sheet: string; used: Range | null; chosen: Range; merged: Range[] }> {
  type Book = { sheets?: { name: string; usedRange?: string | null; merges?: string[] }[]; activeSheet?: number; selection?: string };
  const book = ((await engine("document.inspect")) ?? {}) as Book;
  const { name = "", usedRange = null, merges = [] } = book.sheets?.[book.activeSheet ?? 0] ?? {};
  return { sheet: name, used: usedRange ? rangeOf(usedRange) : null, chosen: rangeOf(book.selection), merged: merges.map(rangeOf) };
}

async function read(engine: Engine, sheet: string, { from, to }: Range, formulas: boolean, limit = most): Promise<Cell[][]> {
  const width = to[0] - from[0] + 1;
  if (width * (to[1] - from[1] + 1) > limit) throw new TooLarge();
  const rows: Cell[][] = [], atOnce = Math.floor(most / width);
  for (let top = from[1]; top <= to[1]; top += atOnce) {
    const range = named({ from: [from[0], top], to: [to[0], Math.min(to[1], top + atOnce - 1)] });
    const { values = [] } = ((await engine("sheet.read", { sheet, range, formulas })) ?? {}) as { values?: Cell[][] };
    for (const row of values) rows.push(row);
  }
  return rows;
}

/** The cells of the sheet shown, all it holds or what is chosen of it; null where that is nothing. */
export async function cellsOf(engine: Engine, which: "all" | "chosen"): Promise<(Cells & { used: Range }) | null> {
  const { sheet, used, chosen, merged } = await sheetShown(engine);
  const range = used && (which === "all" ? used : overlap(used, chosen));
  if (!range) return null;
  const [written, shown] = await Promise.all([read(engine, sheet, range, true), read(engine, sheet, range, false)]);
  return { sheet, used, range, written, shown, merged };
}

/** What a range of a sheet has, as a person wrote it. */
export const cellsIn = (engine: Engine, sheet: string, range: Range): Promise<Cell[][]> => read(engine, sheet, range, true);

/** The values a column of the sheet shown has, from its first row to the last the sheet uses. */
export async function columnOf(engine: Engine, column: number): Promise<{ values: Cell[]; columns: number }> {
  const { sheet, used } = await sheetShown(engine);
  if (!used) return { values: [], columns: 1 };
  const values = await read(engine, sheet, { from: [column, 1], to: [column, used.to[1]] }, false, 2 * most);
  return { values: values.map(([value = null]) => value), columns: used.to[0] };
}

const isFormula = (cell: Cell | undefined, shown?: Cell) => typeof cell === "string" && cell.startsWith("=") && cell !== shown;

/**
 * The ranges formulas fill with more than their own cell, of those that reach into a range, told by the engine at once
 * (sheet.spills, from the Office Editor 1.0.93). An engine before asks a cell at a time: each starts in the range's
 * rows, at a formula with a value beside or below it that is no formula, or comes down into its first row.
 */
async function filled(engine: Engine, cells: Cells & { used: Range }): Promise<Range[]> {
  const told = (await engine("sheet.spills", { sheet: cells.sheet, range: named(cells.range) }).catch(() => null)) as { spills?: { range: string }[] } | null;
  if (!told?.spills) return filledCellByCell(engine, cells);
  return told.spills.map(({ range }) => rangeOf(range)).filter(({ from, to }) => from[0] !== to[0] || from[1] !== to[1]);
}
async function filledCellByCell(engine: Engine, { sheet, used, range }: Cells & { used: Range }): Promise<Range[]> {
  const left = used.from[0], top = range.from[1];
  const rows = await read(engine, sheet, { from: [left, top], to: range.to }, true, 10 * most);
  const value = (cell: Cell | undefined) => cell !== null && cell !== undefined && !isFormula(cell);
  const may = rows.flatMap((row, r) => row.flatMap((cell, c) =>
    (r === 0 ? cell !== null : isFormula(cell) && (r === rows.length - 1 || value(rows[r + 1][c]) || value(row[c + 1]))) ? [a1(left + c, top + r)] : []));
  type Found = { spill?: string | null; spilledFrom?: string | null };
  const look = async (cells: string[]) => (await together({ execute: engine }, cells.map((cell): Call => ["cell.get", { sheet, cell }]))) as Found[];
  const found = await look(may);
  const above = await look([...new Set(found.flatMap(({ spilledFrom }) => spilledFrom ?? []))]);
  return [...found, ...above].flatMap(({ spill }) => (spill ? [rangeOf(spill)] : []));
}

/** The text of cells with the spaces around its words, and runs of them, gone: those it changes, by column and row. A cell a formula fills isn't one. */
export async function spaced(engine: Engine, cells: Cells & { used: Range }): Promise<{ column: number; row: number; text: string }[]> {
  const [left, top] = cells.range.from;
  const found = cells.written.flatMap((row, r) => row.flatMap((value, c) => {
    if (typeof value !== "string" || isFormula(value, cells.shown[r][c])) return [];
    const text = value.replace(/\s+/gu, " ").trim();
    return text === value ? [] : [{ column: left + c, row: top + r, text }];
  }));
  if (!found.length) return found;
  const full = await filled(engine, cells);
  return found.filter(({ column, row }) => !full.some(({ from, to }) => column >= from[0] && column <= to[0] && row >= from[1] && row <= to[1]));
}

/** A block of cells to write, from its first one on: values as they are or, with `parse`, as a person types them; a row left empty is passed over. */
export type Area = { range: string; values: Cell[][]; parse?: boolean };
/** Writes blocks of cells of a sheet, wherever they are in it, as one change: one undo takes them all back. */
export const writeAreas = (engine: Engine, sheet: string, areas: Area[]) =>
  areas.length ? engine("range.setValues", { sheet, areas, parse: false }) : Promise.resolve(undefined);

/** The blocks that write rows of values from a cell on; text that looks like a formula, and an error, are put in after by what a person types for one. */
function areasOf(column: number, row: number, rows: Cell[][], isText: (r: number, c: number) => boolean = () => false): Area[] {
  const typed: Area[] = [];
  const values = rows.map((cells, r) => cells.map((value, c) => {
    const input = typeof value === "object" && value !== null ? value.error : isText(r, c) ? `'${value}` : null;
    if (input === null) return value;
    typed.push({ range: a1(column + c, row + r), values: [[input]], parse: true });
    return null;
  }));
  return [{ range: a1(column, row), values }, ...typed];
}

/** Puts trimmed text in its cells, undone at once, and nothing in any other. */
export async function putTrimmed(engine: Engine, sheet: string, found: { column: number; row: number; text: string }[]): Promise<void> {
  const columns = new Map<number, Map<number, string>>();
  for (const { column, row, text } of found) columns.set(column, (columns.get(column) ?? new Map<number, string>()).set(row, text));
  await writeAreas(engine, sheet, [...columns].flatMap(([column, texts]) => {
    const rows = [...texts.keys()];
    const first = rows[0];
    const values = Array.from({ length: rows[rows.length - 1] - first + 1 }, (_, n): Cell[] => (texts.has(first + n) ? [texts.get(first + n)!] : []));
    return areasOf(column, first, values, (r) => texts.get(first + r)!.startsWith("="));
  }));
}

/**
 * Puts a range's rows in another order, undone at once, as the engine's sort moves them, told the order: all that is in a
 * row's cells goes along — their formatting, text formatted in part, readings, links and notes — and no cell is written
 * again. A column a formula fills stays, as what fills it does: the columns beside it are put in order, a block at a
 * time. A range with cells merged down rows is put in no order: the first of them is answered, to be told.
 */
export async function putInOrder(engine: Engine, cells: Cells & { used: Range }, order: number[]): Promise<Range | null> {
  const { sheet, range, merged } = cells;
  const down = merged.find((merge) => merge.from[1] !== merge.to[1] && overlap(merge, range));
  if (down) return down;
  const [left, top] = range.from;
  const full = await filled(engine, cells);
  const stays = (column: number) => full.some(({ from, to }) => column >= from[0] && column <= to[0]);
  const given = order.map((row) => row + 1);
  for (let first = left; first <= range.to[0]; first++) {
    if (stays(first)) continue;
    let last = first;
    while (last < range.to[0] && !stays(last + 1)) last++;
    await engine("data.sort", { range: `'${sheet.replace(/'/gu, "''")}'!${named({ from: [first, top], to: [last, range.to[1]] })}`, order: given });
    first = last;
  }
  return null;
}
