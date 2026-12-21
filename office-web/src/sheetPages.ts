// The pages of a workbook for someone who may see it and not take it
// (pages.ts): each sheet they see, in its order, as the original shows a
// workbook to them — a table under its columns' letters and beside its rows'
// numbers, its grid ending with the cells it uses —, drawn as the list's
// picture is (sheetPicture.ts). Its page is as wide as the sheet is, which
// the drive shows at that size.
// A sheet starts a page of its own and runs on over as many as it needs; the
// drive is told which pages are whose (`sheets`) and draws them under the
// sheets' tabs. Pictures and charts on a sheet aren't drawn.
import { pdfOfPictures, type PicturedPage } from "./picturePdf";
import { drawCells, sizesOf, type Shown } from "./sheetPicture";
import { Book, type Sheet } from "./workbook";
import type { GivenSheet } from "./previewWire.generated";

/**
 * A sheet's part of the pages, as the drive takes it: its name, how many pages it runs on, whether the file opens
 * at it, how much of them its columns' letters and its rows' numbers take, which the drive keeps in their place as the
 * sheet scrolls, and where its pages stop short of it — past the most rows, columns or pages drawn — how many rows and
 * columns it has, which the drive says under them.
 */
export type SheetPages = GivenSheet & Required<Pick<GivenSheet, "heads">>;

/** A page is this many pixels wide and tall at most: as wide as the drive draws one (internal/pdfpages, WidthMost). */
const side = 2400;
/** How many pixels a 96th of an inch is drawn with, or fewer where a sheet is wider than a page takes; columns past `side` of them aren't drawn. */
const sharpest = 1.5;
/** The most of a sheet drawn, and of a workbook: its pages, one for a sheet at least, and the bytes of their pictures. */
const rowsMost = 2000;
const columnsMost = 104;
const pagesMost = 400;
const picturesMost = 48 << 20;
/** A sheet with less in it still shows its grid to F and 20, as the original's viewer. */
const rowsLeast = 20;
const columnsLeast = 6;
/** The band of the columns' letters, and the column of the rows' numbers, as wide as their figures. */
const headTall = 24;
const numbersWide = (rows: number) => Math.max(46, String(rows).length * 8 + 14);
/** A workbook larger than this is given as its print (engine.ts). */
const bytesMost = 32 << 20;

const head = { ground: "#333437", ink: "#e3e3e3", line: "#707174" }; // check-colors: data — a sheet's headers, as the drive's preview has them (always dark)

/** A column's letters, A being 0. */
export const lettersOf = (column: number): string => (column < 26 ? "" : lettersOf(Math.floor(column / 26) - 1)) + String.fromCharCode(65 + (column % 26));

/** A column's width, in characters, where the file gives none (workbook.ts), and the one the original's viewer gives it: eight letters and their margins, 61px. */
const unsized = 9.14;
const viewed = 61 / 7;

const empty: Sheet = { lines: true, rows: new Map(), columns: [], tables: [], merges: [], usual: { height: 15, width: 9.14 }, used: { rows: 0, columns: 0 } };

export async function pagesOfWorkbook(bytes: Uint8Array, shown: Shown): Promise<{ pdf: Uint8Array; sheets: SheetPages[]; cut?: { sheets: number } } | null> {
  if (bytes.length > bytesMost) return null;
  const book = await Book.of(bytes);
  if (!book?.seen.length) return null;
  const pages: PicturedPage[] = [];
  const sheets: SheetPages[] = [];
  let given = 0;
  const drawn = book.seen.slice(0, pagesMost);
  for (const [index, { name, at }] of drawn.entries()) {
    if (pages.length >= pagesMost || given >= picturesMost) break;
    // Each sheet takes its share of what is left, so that a large sheet doesn't leave those after it
    // out: each is drawn from its start, and one cut short says so (its cut).
    const left = drawn.length - index;
    const pagesHere = Math.max(1, Math.floor((pagesMost - pages.length) / left));
    const bytesHere = Math.floor((picturesMost - given) / left);
    const read = (await book.sheet(name).catch(() => null)) ?? empty;
    const sheet = read.usual.width === unsized ? { ...read, usual: { ...read.usual, width: viewed } } : read;
    const before = pages.length;
    const givenBefore = given;
    let shownTo = { rows: 0, columns: 0 };
    for await (const { page, rows, columns } of pagesOfSheet(book, sheet, at, shown)) {
      pages.push(page);
      given += page.jpeg.length;
      shownTo = { rows, columns };
      if (pages.length - before >= pagesHere || given - givenBefore >= bytesHere) break;
    }
    if (pages.length === before) continue;
    const { used } = sheet;
    const cut = shownTo.rows < used.rows || shownTo.columns < used.columns ? { cut: { rows: used.rows, columns: used.columns } } : {};
    sheets.push({ name: name.slice(0, 100), pages: pages.length - before, ...(at === book.active ? { active: true } : {}), heads: { width: numbersWide(rowsOf(sheet)), height: headTall }, ...cut });
  }
  if (!pages.length) return null;
  // The drive takes the pages' size from the PDF: each sheet's is as wide as it is.
  // Where they stop short of the workbook, how many sheets it has is told with them.
  return { pdf: pdfOfPictures(pages, sharpest), sheets, ...(sheets.length < book.seen.length ? { cut: { sheets: book.seen.length } } : {}) };
}

/** How many of a sheet's rows are drawn. */
const rowsOf = (sheet: Sheet) => Math.min(rowsMost, Math.max(rowsLeast, sheet.used.rows));

/** A sheet's pages, one after another, each as wide as the sheet and no taller than a page, with how many of its rows and columns are drawn by then. */
async function* pagesOfSheet(book: Book, sheet: Sheet, at: number, shown: Shown): AsyncGenerator<{ page: PicturedPage; rows: number; columns: number }> {
  const rows = rowsOf(sheet);
  const reached = Math.min(columnsMost, sheet.used.columns);
  const words = reached && sheet.used.rows ? await shown(at, Math.min(rowsMost, sheet.used.rows), reached) : [];
  const { widthOf, heightOf } = sizesOf(book, sheet, words);
  const lefts = [numbersWide(rows)];
  for (let column = 0; column < columnsMost && column < Math.max(columnsLeast, reached); column++) {
    const next = lefts[column] + widthOf(column);
    if (next > side) break;
    lefts.push(next);
  }
  const wide = lefts[lefts.length - 1];
  const scale = Math.min(sharpest, side / wide);
  const tops = [headTall];
  for (let row = 0; row < rows; row++) tops.push(tops[row] + heightOf(row));
  const tallest = side / scale;
  for (let from = 0, y = 0; from < rows;) {
    let to = from + 1;
    while (to < rows && tops[to + 1] - y <= tallest) to++;
    const bottom = tops[to];
    const canvas = document.createElement("canvas");
    canvas.width = Math.max(1, Math.round(wide * scale));
    canvas.height = Math.min(side, Math.max(1, Math.round((bottom - y) * scale)));
    const context = canvas.getContext("2d")!;
    context.fillStyle = "white"; // check-colors: data — the file's own sheet
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.scale(scale, scale);
    context.translate(0, -y);
    drawCells(context, { book, sheet, words, lefts, tops }, from, to);
    drawHeads(context, lefts, tops, from, to, y === 0);
    const jpeg = await new Promise<Blob | null>((done) => canvas.toBlob(done, "image/jpeg", 0.85));
    if (!jpeg) return;
    yield { page: { jpeg: new Uint8Array(await jpeg.arrayBuffer()), width: canvas.width, height: canvas.height, scale }, rows: to, columns: lefts.length - 1 };
    [from, y] = [to, bottom];
  }
}

/** The rows' numbers beside rows `from` up to `to`, and over the first page the columns' letters. */
export function drawHeads(context: CanvasRenderingContext2D, lefts: number[], tops: number[], from: number, to: number, first: boolean): void {
  const [left, right] = [lefts[0], lefts[lefts.length - 1]];
  context.fillStyle = head.ground;
  context.fillRect(0, tops[from], left, tops[to] - tops[from]);
  if (first) context.fillRect(0, 0, right, tops[0]);
  context.strokeStyle = head.line;
  context.lineWidth = 1;
  context.font = "400 11px Arial, sans-serif";
  context.fillStyle = head.ink;
  context.textAlign = "center";
  context.textBaseline = "middle";
  const rule = (fromX: number, fromY: number, toX: number, toY: number) => {
    context.beginPath();
    context.moveTo(fromX, fromY);
    context.lineTo(toX, toY);
    context.stroke();
  };
  for (let row = from; row < to; row++) {
    if (tops[row + 1] === tops[row]) continue;
    context.fillText(String(row + 1), left / 2, (tops[row] + tops[row + 1]) / 2);
    rule(0, tops[row + 1], left, tops[row + 1]);
  }
  rule(left, tops[from], left, tops[to]);
  if (!first) return;
  for (let column = 0; column < lefts.length - 1; column++) {
    if (lefts[column + 1] === lefts[column]) continue;
    context.fillText(lettersOf(column), (lefts[column] + lefts[column + 1]) / 2, tops[0] / 2);
    rule(lefts[column + 1], 0, lefts[column + 1], tops[0]);
  }
  rule(0, tops[0], right, tops[0]);
}
