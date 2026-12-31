import type { GraphProperty, GraphRow, GraphRowValue, GraphView } from "@/contentGraph";
import { graphWireBounds } from "@/contentGraphWire.generated";
import { copyTextWithMime, LEAFEN_TABLE_ROWS_MIME } from "@/lib/clipboard";
import { spansToPlainText, type Page, type TextSpan } from "@/lib/types";
import { dateOnWritersClock } from "@/lib/writerClock";
import { fitsField } from "@/lib/pasteBound";
import { appToastStack } from "@/lib/productToast";
import { i18next } from "@/i18n";
import { copiedSpansWords } from "@/components/editor/addressWords";
import { graphFilePropertyValue } from "./files";
import type { PropertyValueReadContext } from "./PropValue";
import type { NamedThings } from "./pastedNames";
import type { PastedNames } from "./pasteNamesAsked";
import { columnNames, pastedFiles, tableCellFromText, tableCellText, tableColumnTakesPaste } from "./tableCellClipboard";
import { serializeTableClipboard, TABLE_CLIPBOARD_BOUNDS, tableClipboardCellKept, tableClipboardCellSpans, tableClipboardCopiedValue,
  tableClipboardEntry } from "./tableClipboardModel";
import { pastedDateColumnOrder } from "./tablePasteDates";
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
    values: rows.map((row) => shown.map((property) => {
      const text = tableCellText(property, row, pages), spans = row.values[property.id]?.spans as TextSpan[] | undefined;
      return spans?.length && spansToPlainText(spans) === text ? copiedSpansWords(spans) : text;
    })),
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
 * its value, a date or a number copied from any column of its kind its own,
 * and a title's or a text's its formatting (tableClipboardModel); a column
 * that only shows what Leafen works out takes nothing. A date column reads the days of two numbers
 * pasted into it in one order (tablePasteDates.ts), and a pasted time is the
 * writer's moment, kept on their clock (writerClock.ts) on the rows a paste
 * makes as on those it writes over: a pasted time kept on no clock, its
 * record holding the text pasted, would let a reader in another zone and
 * an agent read other moments than the screen shows. Text of several lines
 * writes only a title or a text (multiLineCell), and a files column takes
 * addresses alone (pastedFiles), its cell keeping its files under other words.
 * The people and the pages the text names that aren't found go to `names`
 * (pasteNamesAsked.ts), and so do the lines with words longer than a cell
 * holds, whose cells keep what they hold: sent, the server refused them with
 * every line that went with them.
 */
export function pastedLines(paste: TablePaste, columns: readonly GraphProperty[], pagesById: Readonly<Record<string, Page>>, names?: PastedNames) {
  // A hole, where the copy had no cell, writes nothing (map keeps it a hole and forEach passes it over).
  const copied = paste.lines.map((cells, line) => cells.map((value, delta) => copiedValue(paste, line, delta, columns[delta], value)));
  // Text read here, a cell's lines with nowhere to go left out.
  const read = (line: number, delta: number) => {
    const value = paste.lines[line][delta], property = columns[delta];
    return value !== undefined && !copied[line][delta] && (!property || multiLineCell(property) || !/[\r\n]/u.test(value.trim()));
  };
  const dayOrders = columns.map((property, delta) => property?.type === "date" ? pastedDateColumnOrder(
    paste.lines.flatMap((cells, line) => read(line, delta) ? [cells[delta]] : []),
    (property.config as { dateFormat?: string } | undefined)?.dateFormat) : undefined);
  let linesLeft = false, wordsLeft = false;
  const things = new Map<string, NamedThings>();
  const known = (property: GraphProperty) => () => {
    const read = things.get(property.id) ?? columnNames(property, { pagesById });
    things.set(property.id, read);
    return read;
  };
  const lines = paste.lines.map((cells, line) => {
    const values: Record<string, GraphRowValue> = {};
    cells.forEach((value, delta) => {
      const property = columns[delta];
      if (!property || !tableColumnTakesPaste(property)) return;
      if (!copied[line][delta] && !read(line, delta)) { linesLeft = true; return; }
      if (property.type === "files" && !copied[line][delta]) {
        const files = pastedFiles(value);
        if (files) values[property.id] = { type: "files", value: graphFilePropertyValue(files) };
        else wordsLeft ||= Boolean(value.trim());
        return;
      }
      if (multiLineCell(property) && value.length > graphWireBounds.textCharacters && !fitsField("", value.trim(), graphWireBounds.textCharacters)) {
        names?.tooLong.add(line + 1);
        return;
      }
      values[property.id] = onWritersClock(copied[line][delta] ?? tableCellFromText(property, value, { pagesById }, dayOrders[delta], names, known(property)));
    });
    return values;
  });
  // A paste that writes nothing for its lines says so: a column copied as
  // plain lines onto a number cell left the
  // person wondering, a spreadsheet's copy of it filling the cells below
  // (tableCellPaste.ts spreadsheetCells). So does one of words on files cells.
  if ((linesLeft || wordsLeft) && lines.every((values) => !Object.keys(values).length)) {
    appToastStack()?.notify(i18next.t(linesLeft ? "databaseView:pasteLinesStayOut" : "databaseView:pasteFilesTakeAddresses"));
  }
  return lines;
}

/**
 * Whether a cell of this column takes text of several lines as its value: a
 * title's and a text's do. Lines pasted as one value (no tab among them,
 * tableCellPaste.ts) on any other kind write nothing and the cell keeps its
 * value. Read as that kind they made one up: a day in 2001 from two days, a
 * number, a choice or a box emptied, a link holding two lines, lines of
 * digits one number with their breaks dropped ("4500000", "2000000",
 * "3000000" made 450000020000003000000): such a paste writes nothing and
 * says so (pastedLines).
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
    ?? (property.type === "date" || property.type === "number" ? tableClipboardCopiedValue(paste.entry, row, column, property.type) : undefined);
  if (kept && kept.type === property.type) return kept;
  const spans = property.type === "title" || property.type === "rich_text" ? tableClipboardCellSpans(paste.entry, row, column, value) : undefined;
  return spans ? { type: property.type, value: spansToPlainText(spans), spans } : undefined;
}

/**
 * The rows a paste's lines past a part's last row make: after that row
 * (`after`, its line) under its parent, each starting with its line's values
 * over its group's value and the values the view's filters give, which made
 * them in its group with the group's value, one ⌘Z taking them back with the
 * values pasted above them, in the lines' order, as copied. A view keeping its own
 * order puts them after that row there too (`order`, given the rows made; null
 * where it keeps none).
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
