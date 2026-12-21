// A workbook read for an OpenDocument file to be made of it (odsOf.ts): its
// sheets in their order, each one's columns, rows and cells — values,
// formulas, formats, merged blocks, notes and links —, its names, and what
// of it an OpenDocument file made here doesn't carry, counted to be said.
import { looksOf, type Font, type Looks } from "./xlsxLooks";
import { formatOf } from "./odsNumbers";
import { all, attribute, first, on, placeOf, rangeOf, unescaped, within, type Parts, type Range, type Related } from "./xlsxParts";

export type Run = { text: string; font?: Font };
export type Formula = { text: string; rows: number; cols: number; array?: Range };
export type Cell = {
  col: number; look: number;
  kind: "number" | "text" | "boolean" | "error" | "date" | "none";
  value?: number | string | boolean; runs?: Run[]; formula?: Formula;
  note?: { author: string; text: string }; link?: string;
};
export type Row = { at: number; height?: number; custom?: boolean; hidden: boolean; look?: number; cells: Cell[] };
export type Column = { from: number; to: number; width?: number; hidden: boolean; look?: number };
export type Sheet = {
  name: string; hidden: boolean; tab: number | null; columns: Column[]; rows: Row[]; merges: Range[];
  frozen: { cols: number; rows: number } | null; filter: Range | null; rowHeight: number; colWidth: number | null; names: Name[];
};
export type Name = { name: string; text: string };
/** What a file made here leaves out, by kind: how many. */
export type Left = Record<"charts" | "pictures" | "conditional" | "validation" | "pivots" | "sparklines" | "tables" | "formulas", number>;
export type Book = { sheets: Sheet[]; looks: Looks; date1904: boolean; names: Name[]; active: number; left: Left };

const nothingLeft = (): Left => ({ charts: 0, pictures: 0, conditional: 0, validation: 0, pivots: 0, sparklines: 0, tables: 0, formulas: 0 });

/** A string the workbook keeps once for many cells, or one written in a cell: its words, and their runs where they differ. */
function stringOf(of: Element, looks: Looks): { text: string; runs?: Run[] } {
  const runs = within(of, "r");
  if (!runs.length) return { text: unescaped(within(of, "t").map((one) => one.textContent ?? "").join("")) };
  const read = runs.map((run): Run => ({ text: unescaped(within(run, "t").map((one) => one.textContent ?? "").join("")), font: within(run, "rPr")[0] ? looks.font(within(run, "rPr")[0]) : undefined }));
  return { text: read.map((run) => run.text).join(""), runs: read };
}

/** The workbook at bytes' parts; null where it isn't one. */
export async function bookOf(parts: Parts): Promise<Book | null> {
  const top = await parts.related("");
  const main = top.find((one) => one.type === "officeDocument")?.target ?? "xl/workbook.xml";
  const workbook = await parts.xml(main);
  if (!workbook || workbook.documentElement.localName !== "workbook") return null;
  const relations = await parts.related(main);
  const looks = await looksOf(parts, relations, formatOf);
  const strings = await (async () => {
    const shared = relations.find((one) => one.type === "sharedStrings");
    const read = shared ? await parts.xml(shared.target) : null;
    return read ? within(read.documentElement, "si").map((one) => stringOf(one, looks)) : [];
  })();
  const left = nothingLeft();
  const date1904 = on(first(workbook, "workbookPr"), "date1904");
  const listed = all(workbook, "sheet").map((one, at) => ({
    at, name: attribute(one, "name") ?? `Sheet${at + 1}`, state: attribute(one, "state") ?? "visible",
    part: relations.find((relation) => relation.id === attribute(one, "id")),
  }));
  const definedNames = all(workbook, "definedName").map((one) => ({
    name: attribute(one, "name") ?? "", text: one.textContent ?? "", scope: attribute(one, "localSheetId"), hidden: on(one, "hidden"),
  })).filter((one) => one.name && !one.name.startsWith("_xlnm.") && !one.hidden);
  const sheets: Sheet[] = [];
  for (const one of listed) {
    if (!one.part) continue;
    if (one.part.type === "chartsheet") {
      left.charts += 1;
      continue;
    }
    if (one.part.type !== "worksheet") continue;
    const read = await parts.xml(one.part.target);
    if (!read) continue;
    const sheet = await sheetOf(parts, one.part.target, read, strings, looks, left);
    sheet.name = one.name;
    sheet.hidden = one.state !== "visible";
    sheet.names = definedNames.filter((name) => name.scope === String(one.at)).map(({ name, text }) => ({ name, text }));
    sheets.push(sheet);
  }
  if (!sheets.length) return null;
  const active = Number(attribute(first(workbook, "workbookView"), "activeTab") ?? 0);
  const names = definedNames.filter((one) => one.scope === null).map(({ name, text }) => ({ name, text }));
  return { sheets, looks, date1904, names, active: Number.isFinite(active) ? active : 0, left };
}

/** One worksheet, read. */
async function sheetOf(parts: Parts, path: string, read: Document, strings: { text: string; runs?: Run[] }[], looks: Looks, left: Left): Promise<Sheet> {
  const root = read.documentElement;
  const relations = await parts.related(path);
  const format = within(root, "sheetFormatPr")[0];
  const tab = within(within(root, "sheetPr")[0], "tabColor")[0] ?? null;
  const columns = within(within(root, "cols")[0], "col").map((col): Column => {
    const width = Number(attribute(col, "width"));
    const look = attribute(col, "style");
    return { from: Number(attribute(col, "min")) - 1, to: Number(attribute(col, "max")) - 1, width: width > 0 ? width : undefined, hidden: on(col, "hidden"), look: look === null ? undefined : Number(look) };
  }).filter((col) => col.from >= 0 && col.to >= col.from && col.to < 16384);
  const shared = new Map<string, { text: string; row: number; col: number }>();
  const rows: Row[] = [];
  let next = 0;
  for (const row of within(within(root, "sheetData")[0], "row")) {
    const at = Number(attribute(row, "r") ?? next + 1) - 1;
    next = at + 1;
    const height = Number(attribute(row, "ht"));
    const look = attribute(row, "s");
    const cells: Cell[] = [];
    let col = 0;
    for (const cell of within(row, "c")) {
      const place = placeOf(attribute(cell, "r") ?? "") ?? { col, row: at };
      col = place.col + 1;
      cells.push(cellOf(cell, place, strings, looks, shared));
    }
    rows.push({ at, height: height > 0 ? height : undefined, custom: on(row, "customHeight"), hidden: on(row, "hidden"),
      look: on(row, "customFormat") && look !== null ? Number(look) : undefined, cells });
  }
  rows.sort((one, two) => one.at - two.at);
  const merges = within(within(root, "mergeCells")[0], "mergeCell").map((one) => rangeOf(attribute(one, "ref") ?? "")).filter((one): one is Range => Boolean(one));
  await notesOf(parts, relations, rows);
  linksOf(root, relations, rows);
  const pane = first(within(root, "sheetViews")[0], "pane");
  const frozen = pane && /frozen/u.test(attribute(pane, "state") ?? "") ? { cols: Number(attribute(pane, "xSplit") ?? 0) || 0, rows: Number(attribute(pane, "ySplit") ?? 0) || 0 } : null;
  const filter = rangeOf(attribute(within(root, "autoFilter")[0], "ref") ?? "");
  await countLeft(parts, root, relations, left);
  const colWidth = Number(attribute(format, "defaultColWidth"));
  const rowHeight = Number(attribute(format, "defaultRowHeight"));
  return {
    name: "", hidden: false, tab: tab ? looks.colour(tab) : null, columns, rows, merges, frozen, filter, names: [],
    rowHeight: rowHeight > 0 ? rowHeight : 15, colWidth: colWidth > 0 ? colWidth : null,
  };
}

/** A cell, read: its value as the file keeps it, its formula, and its format. */
function cellOf(cell: Element, place: { col: number; row: number }, strings: { text: string; runs?: Run[] }[], looks: Looks,
  shared: Map<string, { text: string; row: number; col: number }>): Cell {
  const kind = attribute(cell, "t") ?? "n";
  const look = Number(attribute(cell, "s") ?? 0);
  const made: Cell = { col: place.col, look: look < looks.looks.length ? look : 0, kind: "none" };
  const value = within(cell, "v")[0]?.textContent ?? null;
  const inline = kind === "inlineStr" ? within(cell, "is")[0] : undefined;
  if (inline) {
    const read = stringOf(inline, looks);
    Object.assign(made, { kind: "text", value: read.text, runs: read.runs });
  } else if (value !== null) {
    if (kind === "s") {
      const one = strings[Number(value)];
      if (one) Object.assign(made, { kind: "text", value: one.text, runs: one.runs });
    } else if (kind === "str") Object.assign(made, { kind: "text", value: unescaped(value) });
    else if (kind === "b") Object.assign(made, { kind: "boolean", value: value === "1" || value === "true" });
    else if (kind === "e") Object.assign(made, { kind: "error", value });
    else if (kind === "d") Object.assign(made, { kind: "date", value });
    else if (value.trim() !== "" && Number.isFinite(Number(value))) Object.assign(made, { kind: "number", value: Number(value) });
  }
  const formula = within(cell, "f")[0];
  if (formula) {
    const type = attribute(formula, "t") ?? "normal";
    const text = formula.textContent ?? "";
    const group = attribute(formula, "si");
    if (type === "shared" && group !== null) {
      if (text.trim()) shared.set(group, { text, row: place.row, col: place.col });
      const from = shared.get(group);
      if (from) made.formula = { text: from.text, rows: place.row - from.row, cols: place.col - from.col };
    } else if (type === "array" && text.trim()) {
      made.formula = { text, rows: 0, cols: 0, array: rangeOf(attribute(formula, "ref") ?? "") ?? undefined };
    } else if (type === "normal" && text.trim()) made.formula = { text, rows: 0, cols: 0 };
    else if (type === "dataTable") made.formula = { text: "", rows: 0, cols: 0 };
  }
  return made;
}

/** The notes on a sheet's cells, put on the cells. */
async function notesOf(parts: Parts, relations: Related[], rows: Row[]): Promise<void> {
  const part = relations.find((one) => one.type === "comments");
  const read = part ? await parts.xml(part.target) : null;
  if (!read) return;
  const authors = all(read, "author").map((one) => one.textContent ?? "");
  for (const comment of all(read, "comment")) {
    const place = placeOf(attribute(comment, "ref") ?? "");
    if (!place) continue;
    const text = all(comment, "t").map((one) => unescaped(one.textContent ?? "")).join("");
    cellAt(rows, place).note = { author: authors[Number(attribute(comment, "authorId") ?? 0)] ?? "", text };
  }
}

/** The links on a sheet's cells, put on the cells: an address, or a place in the workbook. */
function linksOf(root: Element, relations: Related[], rows: Row[]): void {
  for (const link of within(within(root, "hyperlinks")[0], "hyperlink")) {
    const range = rangeOf(attribute(link, "ref") ?? "");
    if (!range) continue;
    const outside = relations.find((one) => one.id === attribute(link, "id") && one.outside)?.target;
    const location = attribute(link, "location");
    const address = outside ? `${outside}${location ? `#${location}` : ""}` : location ? `#${location.replace(/!/u, ".").replace(/^'(.*)'\./u, "$1.")}` : null;
    if (address) cellAt(rows, { col: range.c1, row: range.r1 }).link = address;
  }
}

/** The cell at a place, made where the sheet has none there. */
function cellAt(rows: Row[], { col, row }: { col: number; row: number }): Cell {
  let held = rows.find((one) => one.at === row);
  if (!held) {
    held = { at: row, hidden: false, cells: [] };
    rows.push(held);
    rows.sort((one, two) => one.at - two.at);
  }
  let cell = held.cells.find((one) => one.col === col);
  if (!cell) {
    cell = { col, look: 0, kind: "none" };
    held.cells.push(cell);
    held.cells.sort((one, two) => one.col - two.col);
  }
  return cell;
}

/** Counts what of a sheet a file made here doesn't carry: what is drawn over it, its rules and its tables. */
async function countLeft(parts: Parts, root: Element, relations: Related[], left: Left): Promise<void> {
  left.conditional += all(root, "conditionalFormatting").length;
  left.validation += all(root, "dataValidation").length;
  left.sparklines += all(root, "sparklineGroup").length;
  left.tables += relations.filter((one) => one.type === "table").length;
  left.pivots += relations.filter((one) => one.type === "pivotTable").length;
  for (const drawing of relations.filter((one) => one.type === "drawing" && !one.outside)) {
    const read = await parts.xml(drawing.target);
    if (!read) continue;
    for (const anchor of [...read.documentElement.children]) {
      if (!/Anchor$/u.test(anchor.localName)) continue;
      if (all(anchor, "chart").length) left.charts += all(anchor, "chart").length;
      else left.pictures += 1;
    }
  }
}
