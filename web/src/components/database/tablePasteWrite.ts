import type { GraphProperty, GraphRow, GraphRowValue, GraphView } from "@/contentGraph";
import { copyTextWithMime, LEAFEN_TABLE_ROWS_MIME } from "@/lib/clipboard";
import type { Page, TextSpan } from "@/lib/types";
import { dateOnWritersClock } from "@/lib/writerClock";
import { appToastStack } from "@/lib/productToast";
import { i18next } from "@/i18n";
import type { PropertyValueReadContext } from "./PropValue";
import { tableCellFromText, tableCellText, tableColumnTakesPaste } from "./tableCellClipboard";
import { serializeTableClipboard, TABLE_CLIPBOARD_BOUNDS, tableClipboardCellKept, tableClipboardCellSpans, tableClipboardCopiedDate,
  tableClipboardEntry } from "./tableClipboardModel";
import { pastedDateColumnDayFirst } from "./tablePasteDates";
import type { TablePaste } from "./tableCellPaste";
import { tableGroupSeedValue } from "./tableGrouping";
import { lineGroup, lineRowId } from "./viewGroupLines";
import { viewKeepsOwnRowOrder, viewRowOrderPlacing } from "./viewRowOrder";

/**
 * Cells copied from a table's or a timeline's table's rows, row by row: as
 * shown for other apps, with Leafen's own entry of their formatting and, for a
 * paste into the same column, their values (tableClipboardModel).
 */
export function tableCellsClipboard(databaseId: string, rows: readonly GraphRow[], shown: readonly GraphProperty[], context?: PropertyValueReadContext) {
  const pages = { pagesById: context?.pagesById ?? {}, propsByDatabaseId: context?.propsByDatabaseId, bounds: context?.bounds };
  return serializeTableClipboard({ databaseId, rowIds: rows.map((row) => row.id),
    values: rows.map((row) => shown.map((property) => tableCellText(property, row, pages))),
    spans: rows.map((row) => shown.map((property) => (row.values[property.id]?.spans as TextSpan[] | undefined) ?? null)),
    propertyIds: shown.map((property) => property.id), kept: rows.map((row) => shown.map((property) => row.values[property.id] ?? null)) });
}

export function copyTableCells(databaseId: string, rows: readonly GraphRow[], shown: readonly GraphProperty[], context?: PropertyValueReadContext) {
  const payload = tableCellsClipboard(databaseId, rows, shown, context);
  void copyTextWithMime(payload.text, LEAFEN_TABLE_ROWS_MIME, tableClipboardEntry(payload), {}, TABLE_CLIPBOARD_BOUNDS);
}

/**
 * The values each line of a paste gives the columns from the first one on:
 * text read as its column's type, a cell copied from the same column keeping
 * its value, a date copied from any date column its date, and a title's or a
 * text's its formatting (tableClipboardModel); a column that only shows what
 * Leafen works out takes nothing. A date column reads the days of two
 * numbers pasted into it in one order (tablePasteDates.ts), and a pasted
 * time is the writer's moment, kept on their clock (writerClock.ts) on the
 * rows a paste makes as on those it writes over — Notion keeps a pasted time
 * on no clock at all, its record holding the text pasted ("05/11/2026 14:00",
 * read back through its API at "+00:00", seen 2026-11-29), so a reader in
 * another zone and an agent read other moments than the screen shows. Text
 * of several lines writes only a title or a text (multiLineCell).
 */
export function pastedLines(paste: TablePaste, columns: readonly GraphProperty[], pagesById: Readonly<Record<string, Page>>) {
  // A hole, where the copy had no cell, writes nothing (map keeps it a hole and forEach passes it over).
  const copied = paste.lines.map((cells, line) => cells.map((value, delta) => copiedValue(paste, line, delta, columns[delta], value)));
  // Text read here, a cell's lines with nowhere to go left out.
  const read = (line: number, delta: number) => {
    const value = paste.lines[line][delta], property = columns[delta];
    return value !== undefined && !copied[line][delta] && (!property || multiLineCell(property) || !/[\r\n]/u.test(value.trim()));
  };
  const dayFirst = columns.map((property, delta) => property?.type === "date" && pastedDateColumnDayFirst(
    paste.lines.flatMap((cells, line) => read(line, delta) ? [cells[delta]] : []),
    (property.config as { dateFormat?: string } | undefined)?.dateFormat));
  let linesLeft = false;
  const lines = paste.lines.map((cells, line) => {
    const values: Record<string, GraphRowValue> = {};
    cells.forEach((value, delta) => {
      const property = columns[delta];
      if (!property || !tableColumnTakesPaste(property)) return;
      if (!copied[line][delta] && !read(line, delta)) { linesLeft = true; return; }
      values[property.id] = onWritersClock(copied[line][delta] ?? tableCellFromText(property, value, { pagesById }, dayFirst[delta]));
    });
    return values;
  });
  // A paste that writes nothing for its lines says so, where Notion's says
  // nothing: a column copied as plain lines onto a number cell left the
  // person wondering, a spreadsheet's copy of it filling the cells below
  // (tableCellPaste.ts spreadsheetCells).
  if (linesLeft && lines.every((values) => !Object.keys(values).length)) appToastStack()?.notify(i18next.t("databaseView:pasteLinesStayOut"));
  return lines;
}

/**
 * Whether a cell of this column takes text of several lines as its value: a
 * title's and a text's do. Lines pasted as one value (no tab among them,
 * tableCellPaste.ts) on any other kind write nothing and the cell keeps its
 * value, as Notion's (seen 2026-11-30 in Chrome, two tabs at two times: two
 * lines pasted on a date cell, empty or dated, and on a number cell left it
 * as it was, where one line was read as its kind and a word no date reads
 * emptied a date). Read as that kind they made one up: a day in 2001 from
 * two days, a number, a choice or a box emptied, a link holding two lines.
 * Lines of digits alone Notion's number cell took as one number, their
 * breaks dropped ("4500000", "2000000", "3000000" made 450000020000003000000,
 * seen 2026-12-07), which this does not follow: such a paste writes nothing
 * and says so (pastedLines).
 */
function multiLineCell(property: GraphProperty) {
  return property.type === "title" || property.type === "rich_text";
}

function onWritersClock(cell: GraphRowValue): GraphRowValue {
  const value = cell.type === "date" ? dateOnWritersClock(cell.value) : cell.value;
  return value === cell.value ? cell : { ...cell, value };
}

/** What a pasted cell keeps of a copy made in Leafen, undefined where its text is read. */
function copiedValue(paste: TablePaste, line: number, delta: number, property: GraphProperty | undefined, value: string): GraphRowValue | undefined {
  if (!property || !tableColumnTakesPaste(property)) return undefined;
  const [row, column] = paste.from(line, delta);
  const kept = tableClipboardCellKept(paste.entry, row, column, property.id)
    ?? (property.type === "date" ? tableClipboardCopiedDate(paste.entry, row, column) : undefined);
  if (kept && kept.type === property.type) return kept;
  const spans = property.type === "title" || property.type === "rich_text" ? tableClipboardCellSpans(paste.entry, row, column, value) : undefined;
  return spans ? { type: property.type, value, spans } : undefined;
}

/**
 * The rows a paste's lines past a part's last row make: after that row
 * (`after`, its line) under its parent, each starting with its line's values
 * over its group's value and the values the view's filters give — as Notion's,
 * which made them in its group with the group's value, one ⌘Z taking them
 * back with the values pasted above them (2026-11-26, Chrome, two tabs at two
 * times: a table, a grouped table, a timeline's table and a grouped one).
 * Notion put them in the reverse of the lines' order; they come in the lines'
 * order here, as copied. A view keeping its own order puts them after that
 * row there too (`order`, given the rows made; null where it keeps none).
 */
export function pastedRowsMade(table: {
  view: GraphView;
  groupProperty?: GraphProperty;
  /** The values the view's filters give a new row, but those named. */
  filterSeeds(omit: readonly string[]): Readonly<Record<string, unknown>>;
  row(id: string): GraphRow | undefined;
  shownIds(): string[];
}, lines: readonly GraphRow["values"][], after: string) {
  const afterId = lineRowId(after), group = lineGroup(after);
  const seed = group !== undefined && table.groupProperty ? tableGroupSeedValue(table.groupProperty, group, table.view.config) : undefined;
  const grouped = seed !== undefined && table.groupProperty ? { [table.groupProperty.id]: seed } : {};
  const parentId = table.row(afterId)?.subitemParentId ?? null;
  const ownOrder = viewKeepsOwnRowOrder(table.view.config) && !parentId;
  return {
    made: { parentId, afterRowId: ownOrder ? null : afterId, seeds: { ...table.filterSeeds(Object.keys(grouped)), ...grouped }, rows: lines },
    order: (ids: readonly string[]) => ownOrder && ids.length ? viewRowOrderPlacing(table.view.config, table.shownIds(), ids, { id: afterId, side: "after" }) : null,
  };
}
