import type { GraphRowValue } from "@/contentGraph";
import { LEAFEN_TABLE_ROWS_MIME, readTextWithMime, type ClipboardBounds } from "@/lib/clipboard";
import { clipboardServer, otherClipboardServer, otherServerSpans, withoutThreadMarks } from "@/lib/clipboardServer";
import type { TextSpan } from "@/lib/types";
import { copiedSpansWords } from "@/components/editor/addressWords";
import { namesThings, plainWords } from "@/components/editor/copiedWords";

export type TableClipboardPayload = {
  databaseId: string;
  rowIds: string[];
  /** Each cell as the table shows it, the plain text any app reads. */
  values: string[][];
  /** The formatting of title and text values, cell by cell, for a paste in Leafen. */
  spans?: (TextSpan[] | null)[][];
  /** The columns' properties and the cells' kept values, for a paste in Leafen into the same column (a date's and a number's into any of its kind). */
  propertyIds?: string[];
  kept?: (GraphRowValue | null)[][];
};

// Copied cells carry their formatting in Leafen's own clipboard entry; any
// other app reads their plain text.
export const TABLE_CLIPBOARD_BOUNDS = {
  maxTextCharacters: 1_000_000,
  maxHtmlCharacters: 4_000_000,
  maxEntries: 4,
  maxEntryCharacters: 2_000_000,
  maxTotalEntryCharacters: 2_000_000,
} as const satisfies ClipboardBounds;

/** Leafen's own entry of copied cells: their formatting and kept values, and the server whose they are. */
export function tableClipboardEntry(payload: TableClipboardPayload) {
  return JSON.stringify({ version: 2, spans: payload.spans ?? [], propertyIds: payload.propertyIds ?? [], kept: payload.kept ?? [],
    server: clipboardServer() });
}

/**
 * The value a cell copied in Leafen keeps when pasted into the same column
 * of the same server: an option's, a person's or a page's own id rather than
 * its name; its words with no comment or suggested-edit thread
 * (withoutThreadMarks).
 */
export function tableClipboardCellKept(entry: string, row: number, column: number, propertyId: string): GraphRowValue | undefined {
  return copiedCell(entry, row, column, (copy) => Array.isArray(copy.propertyIds) && copy.propertyIds[column] === propertyId
    && otherClipboardServer(copy.server) === null);
}

/**
 * The date or the number a cell copied in Leafen holds, for a paste into
 * another column of its kind: a day and time, or a number, mean the same in
 * any such property and on any server, so the copy keeps it (a
 * day/month/year column's 12/01/2026 became January 12 in a full-date one,
 * the copy's text being 12/01/2026 alone, and a number read from its text
 * would take its point for the reader's own mark between thousands).
 */
export function tableClipboardCopiedValue(entry: string, row: number, column: number, type: "date" | "number"): GraphRowValue | undefined {
  const cell = copiedCell(entry, row, column, () => true);
  return cell?.type === type ? cell : undefined;
}

type CopiedEntry = { version?: number; propertyIds?: unknown; kept?: unknown; server?: unknown };

function copiedCell(entry: string, row: number, column: number, keeps: (copy: CopiedEntry) => boolean): GraphRowValue | undefined {
  if (!entry) return undefined;
  try {
    const parsed = JSON.parse(entry) as CopiedEntry;
    if (parsed.version !== 2 || !Array.isArray(parsed.kept) || !keeps(parsed)) return undefined;
    const cell = (parsed.kept[row] as unknown[] | undefined)?.[column];
    if (!cell || typeof cell !== "object" || typeof (cell as GraphRowValue).type !== "string") return undefined;
    const { spans } = cell as GraphRowValue;
    return Array.isArray(spans) ? { ...cell as GraphRowValue, spans: withoutThreadMarks(spans) } : cell as GraphRowValue;
  } catch {
    return undefined;
  }
}

/**
 * The formatting a pasted cell keeps: spans that still spell its text as copied,
 * naming another server's pages by links to them there (otherServerSpans),
 * with no comment or suggested-edit thread (withoutThreadMarks).
 */
export function tableClipboardCellSpans(entry: string, row: number, column: number, value: string): TextSpan[] | undefined {
  return cellSpansReader(entry)?.(row, column, value);
}

/** Reads the entry's cells (tableClipboardCellSpans), the entry read once. */
function cellSpansReader(entry: string) {
  if (!entry) return null;
  try {
    const { version, spans: cells, server } = JSON.parse(entry) as { version?: number; spans?: unknown; server?: unknown };
    const other = otherClipboardServer(server);
    if ((version !== 1 && version !== 2) || !Array.isArray(cells) || other === undefined) return null;
    return (row: number, column: number, value: string): TextSpan[] | undefined => {
      const cell = (cells[row] as unknown[] | undefined)?.[column];
      if (!Array.isArray(cell) || cell.length === 0) return undefined;
      const spans = cell.filter((span): span is TextSpan => typeof span === "object" && span !== null &&
        typeof (span as TextSpan).text === "string");
      if (spans.length !== cell.length || copiedSpansWords(spans) !== value) return undefined;
      return other ? otherServerSpans(spans, other) : withoutThreadMarks(spans);
    };
  } catch {
    return null;
  }
}

/**
 * The words of a database's copied cells pasted among words, as other apps
 * read them — a tab between cells, a line for each row — with the mentions
 * and equations the cells hold: their text alone named a page to one who may
 * not see it. Null for cells holding none, and for a copy with HTML, which
 * says them itself (rows copied whole, rowPagesClipboard.ts).
 */
export function tableClipboardWords(data: DataTransfer): TextSpan[] | null {
  if (data.getData("text/html")) return null;
  const spansAt = cellSpansReader(readTextWithMime(data, LEAFEN_TABLE_ROWS_MIME, TABLE_CLIPBOARD_BOUNDS));
  if (!spansAt) return null;
  const words: TextSpan[] = [];
  parseTableClipboard(data.getData("text/plain")).forEach((cells, row) => cells.forEach((value, column) => {
    if (row || column) words.push({ text: column ? "\t" : "\n" });
    const spans = spansAt(row, column, value);
    if (spans?.some(namesThings)) words.push(...plainWords(spans));
    else if (value) words.push({ text: quoteTsv(value) });
  }));
  return words.some(namesThings) ? words : null;
}

/** One cell's words among a table's as other apps read them: in quotes where a tab, a line or a quote of its own would break it. */
export function quoteTsv(value: string) {
  return /[\t\n"]/.test(value) ? `"${value.replaceAll('"', '""')}"` : value;
}

export function serializeTableClipboard(payload: TableClipboardPayload) {
  return {
    ...payload,
    text: payload.values.map((row) => row.map(quoteTsv).join("\t")).join("\n"),
  };
}

export function parseTableClipboard(text: string) {
  const rows: string[][] = [[]];
  let value = "";
  let quoted = false;
  for (let index = 0; index < text.length; index += 1) {
    const character = text[index];
    if (character === '"') {
      if (quoted && text[index + 1] === '"') {
        value += '"';
        index += 1;
      } else {
        quoted = !quoted;
      }
      continue;
    }
    if (!quoted && (character === "\t" || character === "\n" || character === "\r")) {
      rows.at(-1)!.push(value);
      value = "";
      if (character === "\r" && text[index + 1] === "\n") index += 1;
      if (character !== "\t") rows.push([]);
      continue;
    }
    value += character;
  }
  rows.at(-1)!.push(value);
  if (rows.length > 1 && rows.at(-1)?.length === 1 && rows.at(-1)?.[0] === "") rows.pop();
  return rows;
}
