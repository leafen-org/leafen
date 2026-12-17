// The picture of a workbook a list shows: the top of its first sheet, drawn
// from how the file writes its cells (workbook.ts) and the words the editor
// shows in them — the drawing its pages are made with too (sheetPages.ts).
// Pictures and charts on the sheet aren't drawn.
import { pictureWidth } from "./pictures";
import { Book, grownHeight, type Edge, type Look, type Sheet } from "./workbook";

/** What the editor shows in a block of cells from A1: each cell's words, and whether they are a number's. */
export type Shown = (sheet: number, rows: number, columns: number) => Promise<{ words: string; number: boolean }[][]>;

/** The widest a sheet is drawn before it is made as small as a list shows it, in pixels, and how tall. */
const widest = 900;
const rowsMost = 60;
/** A workbook larger than this has no picture: reading it again would hold the editor up. */
const bytesMost = 12 << 20;
/** The paper left beside and above it. */
const margin = 12;
const columnsMost = 26;

/** The words shown in a sheet's cells from A1, row by row. */
export type Words = { words: string; number: boolean }[][];

/** A sheet's columns' widths and rows' heights, in pixels: a row with no height of its own as tall as the words shown in it need. */
export function sizesOf(book: Book, sheet: Sheet, words: Words) {
  const widthOf = (column: number) => {
    const given = sheet.columns.find(({ from, to }) => column >= from && column <= to);
    return given?.hidden ? 0 : Math.round((given?.width ?? sheet.usual.width) * 7);
  };
  const heightOf = (row: number) => {
    const given = sheet.rows.get(row);
    if (given?.hidden) return 0;
    if (given?.height) return Math.round((given.height * 4) / 3);
    const usual = Math.round((sheet.usual.height * 4) / 3);
    const largest = Math.max(0, ...(words[row] ?? []).map((cell, column) => (cell.words ? parseFloat(book.look(sheet, row, column).css.fontSize ?? "11") : 0)));
    return largest ? Math.max(usual, grownHeight(largest)) : usual;
  };
  return { widthOf, heightOf };
}

export async function pictureOfWorkbook(bytes: Uint8Array, shown: Shown): Promise<HTMLCanvasElement | null> {
  if (bytes.length > bytesMost) return null;
  const book = await Book.of(bytes);
  const first = book?.seen[0];
  const sheet = first && (await book.sheet(first.name));
  if (!book || !first || !sheet) return null;
  const words = await shown(first.at, rowsMost, columnsMost);
  const { widthOf, heightOf } = sizesOf(book, sheet, words);
  // As wide as what it holds, so a narrow sheet fills the picture and a wide one shows its start.
  const held = Math.max(...words.map((row) => row.reduce((last, cell, at) => (cell.words ? at : last), -1)), 3);
  const lefts = [0];
  for (let column = 0; column < columnsMost; column++) lefts.push(lefts[column] + widthOf(column));
  const wide = Math.min(widest, Math.max(420, lefts[Math.min(columnsMost, held + 1)] + margin * 2));
  const scale = pictureWidth / wide;
  const tall = Math.round(pictureWidth / scale);
  const tops = [0];
  while (tops.length <= rowsMost && tops[tops.length - 1] < tall) tops.push(tops[tops.length - 1] + heightOf(tops.length - 1));
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = pictureWidth;
  const context = canvas.getContext("2d")!;
  context.fillStyle = "white"; // check-colors: data — the file's own sheet
  context.fillRect(0, 0, pictureWidth, pictureWidth);
  context.scale(scale, scale);
  context.translate(margin, margin);
  const columns = lefts.findIndex((left) => left >= wide);
  drawCells(context, { book, sheet, words, lefts: lefts.slice(0, (columns < 0 ? columnsMost : columns) + 1), tops }, 0, tops.length - 1);
  return canvas;
}

/**
 * Draws a sheet's cells of rows `from` up to `to`, of the columns `lefts` has the edges of: their fills, lines
 * and words, each at its edges in `lefts` and `tops`, as Excel draws them.
 */
export function drawCells(context: CanvasRenderingContext2D, { book, sheet, words, lefts, tops }: { book: Book; sheet: Sheet; words: Words; lefts: number[]; tops: number[] },
  from: number, to: number): void {
  const across = lefts.length - 1;
  const merged = (row: number, column: number) => sheet.merges.find(({ top, left, bottom, right }) => row >= top && row <= bottom && column >= left && column <= right);
  // Joined cells are of their first one's ground.
  const fillOf = (row: number, column: number) => {
    const { top, left } = merged(row, column) ?? { top: row, left: column };
    return book.look(sheet, top, left).fill ?? book.table(sheet, top, left)?.fill;
  };
  for (let row = from; row < to; row++) {
    for (let column = 0; column < across; column++) {
      const fill = fillOf(row, column);
      if (!fill || fill.startsWith("linear")) continue;
      context.fillStyle = fill;
      context.fillRect(lefts[column], tops[row], lefts[column + 1] - lefts[column] + 0.5, tops[row + 1] - tops[row] + 0.5);
    }
  }
  const line = (edge: Edge | undefined, fromX: number, fromY: number, toX: number, toY: number) => {
    if (!edge) return;
    context.strokeStyle = edge.colour;
    context.lineWidth = edge.width;
    context.beginPath();
    context.moveTo(fromX, fromY);
    context.lineTo(toX, toY);
    context.stroke();
  };
  const grid: Edge = { width: 1, style: "solid", colour: "#e4e4e4" }; // check-colors: data — a sheet's lines, as Excel draws them
  for (let row = from; row < to; row++) {
    for (let column = 0; column < across; column++) {
      const join = merged(row, column);
      const look = book.look(sheet, row, column);
      const under = book.table(sheet, row, column)?.edges;
      const [left, right, top, bottom] = [lefts[column], lefts[column + 1], tops[row], tops[row + 1]];
      const plain = sheet.lines && !fillOf(row, column) ? grid : undefined;
      if (!join || join.right === column) line(look.edges.right ?? under?.right ?? plain, right, top, right, bottom);
      if (!join || join.bottom === row) line(look.edges.bottom ?? under?.bottom ?? plain, left, bottom, right, bottom);
      if (!join || join.left === column) line(look.edges.left ?? under?.left, left, top, left, bottom);
      if (!join || join.top === row) line(look.edges.top ?? under?.top, left, top, right, top);
    }
  }
  const write = (row: number, column: number, look: Look) => {
    const cell = words[row]?.[column];
    if (!cell?.words) return;
    const join = merged(row, column);
    if (join && (join.top !== row || join.left !== column)) return;
    // A table's letters stand under those of a cell with a format of its own, and over the file's first.
    const table = book.table(sheet, row, column)?.css;
    const css = book.plain(look) ? { ...look.css, ...table } : { ...table, ...look.css };
    const size = (parseFloat(css.fontSize ?? "11") * 4) / 3;
    context.font = `${css.fontStyle ?? "normal"} ${css.fontWeight ?? "400"} ${size}px ${css.fontFamily ?? "Calibri, sans-serif"}`;
    context.fillStyle = css.color ?? "black"; // check-colors: data — the file's own ink
    const [left, top] = [lefts[column], tops[row]];
    let right = lefts[Math.min(across, (join?.right ?? column) + 1)];
    const bottom = tops[Math.min(tops.length - 1, (join?.bottom ?? row) + 1)];
    const side = look.horizontal === "center" || look.horizontal === "centerContinuous" ? "center" : look.horizontal === "right" || (!look.horizontal && cell.number) ? "right" : "left";
    // Words run on over the empty cells after theirs, as Excel's do.
    if (side === "left" && !join && !look.wrap) for (let next = column + 1; next < across && !words[row][next]?.words; next++) right = lefts[next + 1];
    const indent = 3 + (look.indent ?? 0) * 9;
    const x = side === "left" ? left + indent : side === "right" ? right - indent : (left + right) / 2;
    const lines = look.wrap ? wrapped(context, cell.words, right - left - 6) : [cell.words.split("\n")[0]];
    const step = size * 1.25;
    const all = lines.length * step;
    const y = look.vertical === "top" ? top + 2 : look.vertical === "center" ? (top + bottom - all) / 2 : bottom - all - 1;
    context.save();
    context.beginPath();
    context.rect(left, top, right - left, bottom - top);
    context.clip();
    context.textAlign = side;
    context.textBaseline = "middle";
    lines.forEach((text, at) => context.fillText(text, x, y + step * (at + 0.5)));
    context.restore();
  };
  for (let row = from; row < to; row++) for (let column = 0; column < across; column++) write(row, column, book.look(sheet, row, column));
}

/** Words in as many lines as fit a width, broken at spaces, or anywhere in a word too wide. */
function wrapped(context: CanvasRenderingContext2D, text: string, width: number): string[] {
  const lines: string[] = [];
  for (const paragraph of text.split("\n")) {
    let line = "";
    for (const word of paragraph.split(/(?<=\s)/u)) {
      if (line && context.measureText(line + word).width > width) {
        lines.push(line);
        line = "";
      }
      line += word;
    }
    lines.push(line);
  }
  return lines;
}
