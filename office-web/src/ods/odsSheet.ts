// One sheet of a workbook as an OpenDocument table: its columns with their
// widths, its rows with their heights, and its cells — values of the kind
// their format shows, formulas, merged blocks, notes and links. Rows and
// columns alike are written once for a run of the same.
import { openFormulaOf, sheetNamed } from "./odsFormula";
import type { Styles } from "./odsLooks";
import type { Kind } from "./odsNumbers";
import { escaped, paragraphsOf, type Piece } from "./odsText";
import type { Book, Cell, Sheet } from "./xlsxBook";
import { lettersOf, type Range } from "./xlsxParts";

const day = 86_400_000;

/** A date's serial number as the workbook counts it, as a date and time; null for none there is (the program's 29 February 1900). */
export function dateOf(serial: number, date1904: boolean): string | null {
  if (!Number.isFinite(serial) || serial < 0) return null;
  const days = Math.floor(serial);
  if (!date1904 && days === 60) return null;
  const from = date1904 ? Date.UTC(1904, 0, 1) : days < 60 ? Date.UTC(1899, 11, 31) : Date.UTC(1899, 11, 30);
  const iso = new Date(from + days * day + Math.round((serial - days) * day)).toISOString().replace(/\.000Z$|Z$/u, "");
  return iso.endsWith("T00:00:00") ? iso.slice(0, 10) : iso;
}

/** A time as a duration, PT12H30M00S; past a day the hours go on. */
function durationOf(serial: number): string {
  const seconds = Math.round(Math.abs(serial) * 86_400 * 1000) / 1000;
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  const rest = Math.round((seconds % 60) * 1000) / 1000;
  return `${serial < 0 ? "-" : ""}PT${hours}H${String(minutes).padStart(2, "0")}M${String(rest).padStart(2, "0")}S`;
}

/** A column's width in the font's characters, in points: as the program draws it in pixels, seven to a character and some to spare. */
const widthOf = (characters: number) => (Math.trunc(((256 * characters + Math.trunc(128 / 7)) / 256) * 7) * 3) / 4;

type Made = { sheet: Sheet; book: Book; styles: Styles; names: Set<string> };

/** A cell's value as the attributes its kind is written with, and its words as they show. */
function valueOf(cell: Cell, kind: Kind | null, book: Book): { attributes: string; shown: string } {
  const value = cell.value;
  if (cell.kind === "number" && typeof value === "number") {
    const date = kind === "date" ? dateOf(value, book.date1904) : null;
    if (date) return { attributes: ` office:value-type="date" office:date-value="${date}"`, shown: date.replace("T", " ") };
    if (kind === "time") return { attributes: ` office:value-type="time" office:time-value="${durationOf(value)}"`, shown: String(value) };
    if (kind === "percentage") return { attributes: ` office:value-type="percentage" office:value="${value}"`, shown: `${Math.round(value * 1e10) / 1e8}%` };
    return { attributes: ` office:value-type="float" office:value="${value}"`, shown: String(value) };
  }
  if (cell.kind === "boolean") return { attributes: ` office:value-type="boolean" office:boolean-value="${value ? "true" : "false"}"`, shown: value ? "TRUE" : "FALSE" };
  if (cell.kind === "date" && typeof value === "string" && /^\d{4}-\d{2}-\d{2}(T\d{2}:\d{2}(:\d{2}(\.\d+)?)?)?Z?$/u.test(value)) {
    const date = value.replace(/Z$/u, "").replace(/T00:00:00$/u, "");
    return { attributes: ` office:value-type="date" office:date-value="${escaped(date)}"`, shown: date.replace("T", " ") };
  }
  if (cell.kind === "error") return { attributes: ` office:value-type="string" office:string-value=""`, shown: String(value) };
  // Words, and a date the file writes as none there is, as the words it is.
  if (cell.kind === "text" || cell.kind === "date") return { attributes: ` office:value-type="string"`, shown: String(value) };
  return { attributes: "", shown: "" };
}

/** One cell, written; `covered` where a merged block covers it. */
function cellXml(cell: Cell, at: { row: number; col: number }, made: Made, span: Range | undefined, covered: boolean): string {
  const { book, styles, names } = made;
  const { name, kind } = styles.cell(cell.look);
  let attributes = name === "Default" ? "" : ` table:style-name="${name}"`;
  if (span) attributes += ` table:number-columns-spanned="${span.c2 - span.c1 + 1}" table:number-rows-spanned="${span.r2 - span.r1 + 1}"`;
  if (cell.formula) {
    const written = cell.formula.text ? openFormulaOf(cell.formula.text, { rows: cell.formula.rows, cols: cell.formula.cols }, names) : null;
    if (written) {
      attributes += ` table:formula="${escaped(written)}"`;
      const array = cell.formula.array;
      if (array && array.r1 === at.row && array.c1 === at.col) {
        attributes += ` table:number-matrix-columns-spanned="${array.c2 - array.c1 + 1}" table:number-matrix-rows-spanned="${array.r2 - array.r1 + 1}"`;
      }
    } else book.left.formulas += 1;
  }
  const value = valueOf(cell, kind, book);
  attributes += value.attributes;
  const font = book.looks.looks[cell.look]?.font ?? book.looks.base;
  const pieces: Piece[] = cell.kind === "text" && cell.runs ? cell.runs.map((run) => ({ text: run.text, style: run.font ? styles.text(run.font, font) : undefined }))
    : value.shown ? [{ text: value.shown }] : [];
  const note = cell.note ? `<office:annotation>${cell.note.author ? `<dc:creator>${escaped(cell.note.author)}</dc:creator>` : ""}${paragraphsOf([{ text: cell.note.text }])}</office:annotation>` : "";
  const inside = note + (pieces.length ? paragraphsOf(pieces, cell.link) : "");
  const tag = covered ? "table:covered-table-cell" : "table:table-cell";
  return inside ? `<${tag}${attributes}>${inside}</${tag}>` : `<${tag}${attributes}/>`;
}

const repeated = (tag: string, count: number, attributes = "") => `<${tag}${attributes}${count > 1 ? ` table:number-columns-repeated="${count}"` : ""}/>`;

/** The sheet as an OpenDocument table. */
export function tableOf(sheet: Sheet, book: Book, styles: Styles, names: Set<string>): string {
  const made: Made = { sheet, book, styles, names };
  const masters = new Map<string, Range>();
  const covered = new Set<string>();
  for (const merge of sheet.merges) {
    masters.set(`${merge.r1},${merge.c1}`, merge);
    for (let row = merge.r1; row <= merge.r2; row += 1) for (let col = merge.c1; col <= merge.c2; col += 1) if (row !== merge.r1 || col !== merge.c1) covered.add(`${row},${col}`);
  }
  // Counted, not spread: a sheet's cells are more than a call takes arguments.
  let lastData = -1;
  for (const row of sheet.rows) for (const cell of row.cells) lastData = Math.max(lastData, cell.col);
  for (const merge of sheet.merges) lastData = Math.max(lastData, merge.c2);
  const lastColumn = Math.min(16383, sheet.columns.reduce((most, column) => Math.max(most, Math.min(column.to, Math.max(lastData, column.from))), lastData));
  const columns: string[] = [];
  const defaultWidth = sheet.colWidth ? widthOf(sheet.colWidth) : 48;
  let previous = "";
  let count = 0;
  for (let col = 0; col <= Math.max(0, lastColumn) + 1; col += 1) {
    const column = sheet.columns.find((one) => col >= one.from && col <= one.to);
    const look = column?.look === undefined ? "Default" : styles.cell(column.look).name;
    const now = col > lastColumn && col > 0 ? "" : `<table:table-column table:style-name="${styles.column(column?.width ? widthOf(column.width) : defaultWidth)}"${
      column?.hidden ? ` table:visibility="collapse"` : ""} table:default-cell-style-name="${look}"`;
    if (now !== previous && previous) columns.push(`${previous}${count > 1 ? ` table:number-columns-repeated="${count}"` : ""}/>`);
    if (now !== previous) count = 0;
    previous = now;
    count += 1;
  }
  const lastRow = Math.max(sheet.rows.reduce((most, row) => Math.max(most, row.at), -1), sheet.merges.reduce((most, merge) => Math.max(most, merge.r2), -1));
  const byRow = new Map(sheet.rows.map((row) => [row.at, row]));
  const rows: string[] = [];
  const empty = `<table:table-row table:style-name="${styles.row(sheet.rowHeight, false)}"`;
  let gap = 0;
  const closeGap = () => {
    if (gap) rows.push(`${empty}${gap > 1 ? ` table:number-rows-repeated="${gap}"` : ""}><table:table-cell/></table:table-row>`);
    gap = 0;
  };
  for (let at = 0; at <= Math.max(0, lastRow); at += 1) {
    const row = byRow.get(at);
    const merged = sheet.merges.some((merge) => at >= merge.r1 && at <= merge.r2);
    if (!row?.cells.length && !merged && !row?.height && !row?.hidden && row?.look === undefined) {
      gap += 1;
      continue;
    }
    closeGap();
    const cells = new Map((row?.cells ?? []).map((cell) => [cell.col, cell]));
    const last = Math.max((row?.cells ?? []).reduce((most, cell) => Math.max(most, cell.col), -1),
      sheet.merges.reduce((most, merge) => (at >= merge.r1 && at <= merge.r2 ? Math.max(most, merge.c2) : most), -1));
    let written = "";
    let blank = 0;
    for (let col = 0; col <= last; col += 1) {
      const key = `${at},${col}`;
      const cell = cells.get(col);
      if (!cell && !covered.has(key)) {
        blank += 1;
        continue;
      }
      if (blank) written += repeated("table:table-cell", blank);
      blank = 0;
      written += cell ? cellXml(cell, { row: at, col }, made, masters.get(key), covered.has(key)) : "<table:covered-table-cell/>";
    }
    const style = styles.row(row?.height ?? sheet.rowHeight, Boolean(row?.custom && row.height));
    const look = row?.look === undefined ? "" : ` table:default-cell-style-name="${styles.cell(row.look).name}"`;
    rows.push(`<table:table-row table:style-name="${style}"${row?.hidden ? ` table:visibility="collapse"` : ""}${look}>${written || "<table:table-cell/>"}</table:table-row>`);
  }
  closeGap();
  const local = namedExpressions(sheet.names, book, names);
  return `<table:table table:name="${escaped(sheet.name)}" table:style-name="${styles.table(sheet.hidden, sheet.tab)}">${columns.join("")}${rows.join("") || `${empty}><table:table-cell/></table:table-row>`}${
    local ? `<table:named-expressions>${local}</table:named-expressions>` : ""}</table:table>`;
}

/** Names as an OpenDocument file keeps them: a reference as a named range, anything else as a named expression. */
export function namedExpressions(list: Book["names"], book: Book, carried: Set<string>): string {
  const anchor = `$${sheetNamed(book.sheets[0]?.name ?? "Sheet1")}.$A$1`;
  return list.filter((one) => carried.has(one.name.toUpperCase())).map((one) => {
    const formula = openFormulaOf(one.text, { rows: 0, cols: 0 }, carried) ?? "";
    const range = /^of:=\[(\$[^\]]+)\]$/u.exec(formula);
    if (range) {
      const base = range[1].split(":")[0];
      return `<table:named-range table:name="${escaped(one.name)}" table:base-cell-address="${escaped(base)}" table:cell-range-address="${escaped(range[1])}"/>`;
    }
    return `<table:named-expression table:name="${escaped(one.name)}" table:base-cell-address="${escaped(anchor)}" table:expression="${escaped(formula)}"/>`;
  }).join("");
}

/** A filter's block on a sheet, as an address that names the sheet at both ends. */
export const filterAddress = (sheet: string, range: Range): string =>
  `${sheetNamed(sheet)}.${lettersOf(range.c1)}${range.r1 + 1}:${sheetNamed(sheet)}.${lettersOf(range.c2)}${range.r2 + 1}`;
