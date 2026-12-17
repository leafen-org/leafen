import type { PrintPaperFormat } from "./printExportDocument";
import { footTitles } from "./printSheetFoot";

/**
 * How WebKit prints the printable export on its sheets, for the Mac app's
 * PDF saved straight to a file (desktopPdfFile.ts), and what it lacks there
 * of Chrome's print: the title at each sheet's
 * foot, which Chrome takes from the document's page margin boxes
 * (workspace_export_print_sheets.go) and the app draws for WebKit, which has
 * none — this says which page's title each sheet carries — and a table's
 * rows kept whole, its header row printed again at the head of each sheet it
 * goes on to, which WebKit does neither of: it breaks a row's cells across
 * two sheets and prints the header row once. Here such a table is cut, at
 * each row that would start or break across a sheet, into tables of their
 * own, the next starting a new sheet with the header row again, their
 * columns as wide as the whole table's.
 *
 * Where WebKit breaks the sheets is found before printing, by laying the
 * document out in columns the size of a sheet: WebKit breaks columns as it
 * breaks sheets (2026-11-29, the Mac app's WebKit: 425 blocks and rows of a
 * 67-sheet export with a database, a table, headings, code and 60 row pages,
 * each on the same sheet printed as laid out).
 */

/** The export's papers in points, as macOS sizes them (desktop/print_file_darwin.go). */
const PAPER_POINTS: Readonly<Record<PrintPaperFormat, readonly [number, number]>> = {
  A4: [595.28, 841.89], A3: [841.89, 1190.55], Letter: [612, 792], Legal: [612, 1008], Tabloid: [792, 1224],
};

/** A PDF export's margin, an inch, which the app's print sets all round. */
const MARGIN_POINTS = 72;

/**
 * WebKit lays a printed sheet out 1.25 times as wide and tall in CSS pixels as
 * its printable area is in points (WebCore's PrintContext, its least shrink),
 * so a pixel prints at 0.8pt.
 */
const WEBKIT_PIXELS_PER_POINT = 1.25;

/** The zoom that has WebKit print a pixel at Chrome's 0.75pt, so a PDF from the Mac app matches one from Chrome. */
export const WEBKIT_PRINT_ZOOM = 0.75 * WEBKIT_PIXELS_PER_POINT;

/** Which title (an index in titles) each printed sheet carries at its foot, in order. */
export type PrintSheets = { titles: string[]; sheets: number[] };

/** A printed sheet's size as WebKit lays it out, in CSS pixels. */
export function webKitSheetSize(paper: PrintPaperFormat) {
  const [width, height] = PAPER_POINTS[paper] ?? PAPER_POINTS.A4;
  return {
    width: (width - 2 * MARGIN_POINTS) * WEBKIT_PIXELS_PER_POINT,
    height: (height - 2 * MARGIN_POINTS) * WEBKIT_PIXELS_PER_POINT,
  };
}

type Sheets = {
  /** The sheet a box starts on, from 0. */
  of(rect: DOMRect): number;
  /** Whether a box breaks across sheets. */
  broken(element: Element): boolean;
  /** A box's height, across the sheets it is on. */
  height(element: Element): number;
  sheetHeight: number;
  /** Pixels of the layout per CSS pixel of the document's body. */
  scale: number;
};

/**
 * Lays the document out as WebKit prints it, its sheets as columns: Chrome's
 * print-only rules applied, the body a sheet wide and tall, each break to a
 * new sheet a break to a new column. Returns the way back.
 */
function layOutAsSheets(printed: Document, size: { width: number; height: number }) {
  const body = printed.body;
  const print: string[] = [];
  for (const sheet of Array.from(printed.styleSheets)) {
    let rules: CSSRuleList;
    try {
      rules = sheet.cssRules;
    } catch {
      continue;
    }
    for (const rule of Array.from(rules)) {
      const media = (rule as CSSMediaRule).media?.mediaText ?? "";
      if (/\bprint\b/u.test(media) && "cssRules" in rule) {
        for (const inner of Array.from((rule as CSSMediaRule).cssRules)) print.push(inner.cssText);
      }
    }
  }
  const breaks: [HTMLElement, string, string][] = [];
  for (const element of Array.from(body.querySelectorAll<HTMLElement>("*"))) {
    const style = printed.defaultView?.getComputedStyle(element);
    if (style?.breakBefore === "page" || style?.breakAfter === "page") {
      breaks.push([element, element.style.breakBefore, element.style.breakAfter]);
      if (style.breakBefore === "page") element.style.breakBefore = "column";
      if (style.breakAfter === "page") element.style.breakAfter = "column";
    }
  }
  const zoom = parseFloat(printed.defaultView?.getComputedStyle(body).zoom ?? "1") || 1;
  const sheets = printed.createElement("style");
  sheets.textContent = `${print.join("\n")}\nbody{columns:${size.width / zoom}px;column-gap:0;column-fill:auto;` +
    `width:${size.width / zoom}px;height:${size.height / zoom}px;margin:0;max-width:none;overflow:visible}`;
  printed.head.append(sheets);
  return () => {
    sheets.remove();
    for (const [element, before, after] of breaks) {
      element.style.breakBefore = before;
      element.style.breakAfter = after;
    }
  };
}

function measureSheets(printed: Document): Sheets {
  const body = printed.body;
  const box = body.getBoundingClientRect();
  const cssWidth = parseFloat(printed.defaultView?.getComputedStyle(body).width ?? "") || box.width;
  const of = (rect: DOMRect) => Math.max(0, Math.floor((rect.left - box.left + 1) / box.width));
  return {
    of,
    broken(element) {
      const rects = element.getClientRects();
      if (rects.length === 0) return false;
      const first = rects[0], last = rects[rects.length - 1];
      return of(first) !== of(last) || last.bottom > box.top + box.height + 0.5;
    },
    height: (element) => Array.from(element.getClientRects()).reduce((sum, rect) => sum + rect.height, 0),
    sheetHeight: box.height,
    scale: box.width / cssWidth,
  };
}

/** Sets an auto-sized table's columns to the widths they have, so each part cut from it keeps them. */
function fixColumns(table: HTMLTableElement, sheets: Sheets) {
  const style = table.ownerDocument.defaultView?.getComputedStyle(table);
  if (style?.tableLayout === "fixed") return;
  const row = table.rows[0];
  if (!row || Array.from(row.cells).some((cell) => cell.colSpan > 1)) return;
  const columns = table.ownerDocument.createElement("colgroup");
  for (const cell of Array.from(row.cells)) {
    const column = table.ownerDocument.createElement("col");
    column.style.width = `${(cell.getClientRects()[0]?.width ?? 0) / sheets.scale}px`;
    columns.append(column);
  }
  table.querySelectorAll(":scope > colgroup").forEach((group) => group.remove());
  if (table.caption) table.caption.after(columns);
  else table.prepend(columns);
  // Its first sheet's part: the bounding box of a table on two sheets spans both.
  table.style.width = `${(table.getClientRects()[0]?.width ?? 0) / sheets.scale}px`;
  table.style.tableLayout = "fixed";
}

function bodyRows(table: HTMLTableElement) {
  return Array.from(table.rows).filter((row) => row.parentElement !== table.tHead && row.parentElement !== table.tFoot);
}

/**
 * The first of a table's rows that would start a sheet after the one its
 * head (or first row) is on, or break across sheets — none (-1). It is 0 when
 * the first row would, and the table then starts a sheet of its own; a part
 * cut from a table starts one already, so its first row is let be. A row
 * taller than a sheet breaks wherever it is put.
 */
function rowStartingNextSheet(table: HTMLTableElement, rows: HTMLTableRowElement[], sheets: Sheets, cut: boolean) {
  const head = table.tHead;
  const start = (head ?? rows[0]).getClientRects()[0];
  if (!start) return -1;
  const first = sheets.of(start);
  const room = sheets.sheetHeight - (head ? sheets.height(head) : 0);
  for (let index = cut ? 1 : 0; index < rows.length; index++) {
    const row = rows[index];
    const rect = row.getClientRects()[0];
    if (!rect) continue;
    if (sheets.of(rect) !== first) return index;
    if (sheets.broken(row) && sheets.height(row) <= room) return index;
  }
  return -1;
}

/** Moves a table's rows from at on into a copy of it after it, with its header row, starting a new sheet. */
function cutTable(table: HTMLTableElement, rows: HTMLTableRowElement[], at: number) {
  const next = table.cloneNode(false) as HTMLTableElement;
  next.removeAttribute("id");
  for (const part of Array.from(table.children)) {
    if (part.tagName !== "COLGROUP" && part.tagName !== "THEAD") continue;
    const copy = part.cloneNode(true) as HTMLElement;
    copy.removeAttribute("id");
    copy.querySelectorAll("[id]").forEach((named) => named.removeAttribute("id"));
    next.append(copy);
  }
  const sections = new Map<Element, HTMLElement>();
  for (const row of rows.slice(at)) {
    const from = row.parentElement ?? table;
    let into = sections.get(from);
    if (!into) {
      into = from === table ? next : from.cloneNode(false) as HTMLElement;
      if (into !== next) next.append(into);
      sections.set(from, into);
    }
    into.append(row);
  }
  table.after(next);
  return next;
}

/** Cuts each table that goes on to another sheet (see above); returns the cuts, each a break to a new sheet. */
function keepTablesWhole(printed: Document, sheets: () => Sheets) {
  const breaks: HTMLTableElement[] = [];
  const tables = Array.from(printed.querySelectorAll("table")).filter((table) => !table.parentElement?.closest("table"));
  for (const table of tables) {
    let part: HTMLTableElement | null = table;
    let fixed = false;
    for (let cut = 0; part && cut < 1000; cut++) {
      const rows = bodyRows(part);
      if (rows.length === 0) break;
      const measured = sheets();
      const at = rowStartingNextSheet(part, rows, measured, part !== table);
      if (at < 0) break;
      if (at === 0) {
        // The header row alone would end the sheet: the table starts the next.
        if (part.style.breakBefore === "column") break;
        part.style.breakBefore = "column";
        breaks.push(part);
        continue;
      }
      if (!fixed) {
        fixColumns(table, measured);
        fixed = true;
      }
      part = cutTable(part, rows, at);
      part.style.breakBefore = "column";
      breaks.push(part);
    }
  }
  return breaks;
}

/**
 * Prepares a loaded printable export for WebKit's print on paper: its tables
 * cut where they go on to another sheet, and the title each sheet carries.
 * The frame is laid out a sheet wide while it is measured.
 */
export function prepareWebKitSheets(frame: HTMLIFrameElement, printed: Document, paper: PrintPaperFormat): PrintSheets {
  const size = webKitSheetSize(paper);
  const kept = [frame.style.width, frame.style.height];
  frame.style.width = `${size.width}px`;
  frame.style.height = `${size.height}px`;
  const restore = layOutAsSheets(printed, size);
  let breaks: HTMLTableElement[] = [];
  try {
    breaks = keepTablesWhole(printed, () => measureSheets(printed));
    const measured = measureSheets(printed);
    const { own, pages } = footTitles(printed);
    const titles = [own];
    const starts: { sheet: number; title: number }[] = [];
    for (const page of pages) {
      const rect = printed.getElementById(page.id)?.getClientRects()[0];
      if (!rect) continue;
      titles.push(page.title);
      starts.push({ sheet: measured.of(rect), title: titles.length - 1 });
    }
    starts.sort((one, other) => one.sheet - other.sheet);
    const end = printed.createElement("div");
    printed.body.append(end);
    const last = measured.of(end.getBoundingClientRect());
    end.remove();
    const sheets: number[] = [];
    for (let sheet = 0, at = 0, title = 0; sheet <= last; sheet++) {
      while (at < starts.length && starts[at].sheet <= sheet) title = starts[at++].title;
      sheets.push(title);
    }
    return { titles, sheets };
  } finally {
    restore();
    for (const part of breaks) part.style.breakBefore = "page";
    [frame.style.width, frame.style.height] = kept;
  }
}
