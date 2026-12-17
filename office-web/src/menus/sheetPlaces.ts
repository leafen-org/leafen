// A spreadsheet's lines whose names say what is chosen, as the original's:
// "Delete row 3", "Insert 2 rows above", "Up to column C", "Sort sheet by
// column B (A to Z)" — read from the selection the menus were drawn with —,
// and the freezes, which keep the other way's as it was.
import { t } from "../i18n";
import { runs, type Do, type Here, type Line } from "./types";

/** A column's letters by its number from 1, and back. */
export const letters = (column: number): string => {
  let name = "";
  for (let n = column; n > 0; n = Math.floor((n - 1) / 26)) name = String.fromCharCode(65 + ((n - 1) % 26)) + name;
  return name;
};
const numberOf = (name: string) => [...name.toUpperCase()].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0);

type Span = { rows: [number, number]; columns: [number, number] };
/** The rows and columns a selection like "B2:C5" (its first range) spans, a whole row's or column's too. */
export function spanOf(selection: unknown): Span {
  const [first = "A1", last = first] = String(selection ?? "A1").split(",")[0].replace(/\$/gu, "").split(":");
  const part = (cell: string) => /^([A-Z]*)(\d*)$/iu.exec(cell) ?? ["", "A", "1"];
  const [, fromColumn, fromRow] = part(first);
  const [, toColumn, toRow] = part(last);
  const columns: [number, number] = fromColumn ? [numberOf(fromColumn), numberOf(toColumn || fromColumn)] : [1, 16384];
  const rows: [number, number] = fromRow ? [Number(fromRow), Number(toRow || fromRow)] : [1, 1048576];
  return { rows: [Math.min(...rows), Math.max(...rows)], columns: [Math.min(...columns), Math.max(...columns)] };
}
const spanAt = (here: Here) => spanOf(here.view.selection);
/** The cell the person is at: its row, and its column's number. */
const cellAt = (here: Here) => {
  const at = /^\$?([A-Z]+)\$?(\d+)/iu.exec(String(here.view.activeCell ?? here.view.selection ?? "A1"));
  return { row: Number(at?.[2] ?? 1), column: numberOf(at?.[1] ?? "A") };
};

/** Edit › Delete's row and column lines, as the original names them: "Delete row 3", "Delete rows 2 - 5". */
export const deleteRowLine: Line = runs("table.deleteRow", "home.deleteRows", undefined, { textAt: (here) => {
  const [from, to] = spanAt(here).rows;
  return from === to ? t("delete.row", { n: from }) : t("context.deleteRows", { from, to });
} });
export const deleteColumnLine: Line = runs("table.deleteColumn", "home.deleteColumns", undefined, { textAt: (here) => {
  const [from, to] = spanAt(here).columns;
  return from === to ? t("delete.column", { column: letters(from) }) : t("context.deleteColumns", { from: letters(from), to: letters(to) });
} });

/** As many rows or columns as are chosen, below or right of them: the original's Insert 2 rows below. */
const beside = (what: "row" | "column"): Do => async (doing) => {
  const at = (await doing.run("document.inspect")) as { selection?: string } | undefined;
  const { rows, columns } = spanOf(at?.selection);
  if (what === "row") return void (await doing.run("home.insertRows", { rows: `${rows[1] + 1}:${rows[1] + 1 + rows[1] - rows[0]}` }));
  await doing.run("home.insertColumns", { cols: `${letters(columns[1] + 1)}:${letters(columns[1] + 1 + columns[1] - columns[0])}` });
};
const counted = (one: Parameters<typeof t>[0], many: Parameters<typeof t>[0], way: "rows" | "columns") => (here: Here) => {
  const [from, to] = spanAt(here)[way];
  return to === from ? t(one) : t(many, { n: to - from + 1 });
};
/** Insert › Rows and Columns, counted as the original's. */
export const rowLines: Line[] = [
  runs("insert.rowAbove", "home.insertRows", undefined, { textAt: counted("insert.rowAbove", "context.rowsAbove", "rows") }),
  { label: "insert.rowBelow", do: beside("row"), textAt: counted("insert.rowBelow", "context.rowsBelow", "rows") },
];
export const columnLines: Line[] = [
  runs("insert.columnLeft", "home.insertColumns", undefined, { textAt: counted("insert.columnLeft", "context.columnsLeft", "columns") }),
  { label: "insert.columnRight", do: beside("column"), textAt: counted("insert.columnRight", "context.columnsRight", "columns") },
];

/**
 * Freezes the rows, or the columns, the line says, the other way's freeze kept as it is: read when it is pressed,
 * the cell at the person a row or column of its own.
 */
const freezeTo = (way: "rows" | "columns", count: (here: Here) => number): Do => async (doing) => {
  const here = doing.here?.();
  const at = (await doing.run("document.inspect")) as { sheets?: { freeze?: [number, number] | null }[]; activeSheet?: number; activeCell?: string; selection?: string } | undefined;
  const [rows, columns] = at?.sheets?.[at.activeSheet ?? 0]?.freeze ?? [0, 0];
  const wanted = count({ ...(here ?? { picked: false }), view: { ...here?.view, activeCell: at?.activeCell, selection: at?.selection } });
  const [r, c] = way === "rows" ? [wanted, columns] : [rows, wanted];
  await (r || c ? doing.run("view.freezePanes", { cell: `${letters(c + 1)}${r + 1}` }) : doing.run("view.unfreezePanes"));
};
/** View › Freeze, as the original's nine: no rows, one, two, up to the person's row; the same of the columns. */
export const freezeLines: Line[] = [
  { label: "freeze.noRows", do: freezeTo("rows", () => 0) },
  { label: "freeze.row", do: freezeTo("rows", () => 1) },
  { label: "freeze.rows", do: freezeTo("rows", () => 2) },
  { label: "freeze.upToRow", do: freezeTo("rows", (here) => cellAt(here).row), textAt: (here) => t("freeze.upToRow", { n: cellAt(here).row }) },
  "line",
  { label: "freeze.noColumns", do: freezeTo("columns", () => 0) },
  { label: "freeze.column", do: freezeTo("columns", () => 1) },
  { label: "freeze.columns", do: freezeTo("columns", () => 2) },
  { label: "freeze.upToColumn", do: freezeTo("columns", (here) => cellAt(here).column), textAt: (here) => t("freeze.upToColumn", { column: letters(cellAt(here).column) }) },
];

/** The column of the cell the person is at, as the original's sort lines name it, in bold. */
const columnNamed = (here: Here) => t("menu.columnNamed", { column: letters(cellAt(here).column) });
/** Data › Sort sheet's two, by the column of the cell the person is at, named by it. */
export const sortSheetLines: Line[] = [
  runs("data.ascending", "data.sortAscending", undefined, { textAt: (here) => t("data.sortSheetUp", { column: letters(cellAt(here).column) }), strong: columnNamed }),
  runs("data.descending", "data.sortDescending", undefined, { textAt: (here) => t("data.sortSheetDown", { column: letters(cellAt(here).column) }), strong: columnNamed }),
];

/** Data's filter line, as the original's: Create a filter, or Remove filter where the sheet has one. */
export const filterLine: Line = runs("data.filter", "data.filter", undefined, { textAt: (here) => t(here.view.filtered ? "data.deleteFilter" : "data.filter") });
