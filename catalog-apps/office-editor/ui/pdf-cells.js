// Which of the letters the spreadsheet engine sets in its Chinese-collection
// font belong to bold or italic cells. The engine prints a cell's letters of
// its standard fonts in the face of the cell's style (Helvetica-Bold,
// Helvetica-Oblique …), but those of the Chinese font in the one face that
// font has, so a bold "굵게" printed regular and an italic one upright. A run
// of them takes the style its cell's standard-font text shows (the space
// between two words is set in one too); a cell with none, a word of Hangul
// alone, is looked up in the workbook: the engine's pages say which sheet,
// columns and rows each PDF page prints, and its HTML of the active sheet —
// or, where the print holds another sheet, its whole workbook as JSON —
// which cells of those hold the run's text and their style; where cells of
// the same text differ, the one its row's texts put it in. A run of no such
// cell stays as the engine printed it.

import { codeUnits, contentTokens } from "./pdf-file.js";
import { literalBytes } from "./pdf-lines.js";

/** The letters 128 to 159 of the standard fonts' encoding (WinAnsi), as text. */
const winAnsiHigh = "€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ";

/** Text with its white space taken out, as a cell's text is compared. */
const bare = (text) => text.replace(/\s+/gu, "");

/** A style's key, for comparing two. */
const keyOf = ({ bold, italic }) => `${bold}/${italic}`;

/** A string operand's bytes: a hex string's digits in pairs, a literal string's escapes read. */
function stringBytes(word) {
  if (!word.startsWith("<")) return literalBytes(word.slice(1, -1));
  return (word.slice(1, -1).replace(/\s+/gu, "").match(/../gu) ?? []).map((pair) => Number.parseInt(pair, 16));
}

/**
 * A page's cells as its content draws them: each text block (what one `q`
 * holds, clipped to its cell) with the top of its clip and its text, and for
 * each `<hex> Tj` in font `name` — counted as pdf-fonts.js counts them — its
 * style ({ bold, italic }) where the block's standard-font text tells it:
 * that of the nearest such run before it, else after it; null where the
 * block has none. `standard` names the page's standard fonts by resource name,
 * and `extended` those it sets the Latin Extended-A letters in (byte 128 + n
 * is U+0100 + n, in the face its name says).
 */
export function cellBlocks(content, name, standard, extended = new Map()) {
  const blocks = [], styles = [], operands = [], open = [];
  // A text object's baseline and whether its first text was counted: a block of several on one baseline is a cell
  // formatted in part, whose runs the engine sets one text object each.
  let font = "", rectangle = null, serial = 0, baseline = null, counted = true;
  const token = contentTokens();
  for (let found = token.exec(content); found; found = token.exec(content)) {
    const word = found[0];
    if (/^\s/u.test(word) || word.startsWith("%")) continue;
    if (word === "q") open.push({ id: (serial += 1), clip: null, block: null });
    else if (word === "Q") open.pop();
    else if (word === "re" && operands.length >= 4) rectangle = operands.slice(-4).map((operand) => Number(operand.word));
    else if ((word === "W" || word === "W*") && open.length) open.at(-1).clip = rectangle;
    else if (word === "Tf" && operands.length >= 2) font = operands.at(-2).word;
    else if (word === "BT") counted = false;
    else if (word === "Tm" && operands.length >= 6) baseline = operands.at(-1).word;
    else if (word === "Tj" && operands.length >= 1) {
      const string = operands.at(-1).word, own = open.at(-1) ?? { clip: null, block: null };
      if (!own.block) {
        const clip = own.clip ?? open.findLast((one) => one.clip)?.clip;
        own.block = { top: clip ? Math.round((clip[1] + clip[3]) * 100) / 100 : null, text: "", runs: [], marks: [], at: [], objects: [] };
        blocks.push(own.block);
      }
      const block = own.block;
      if (!counted) block.objects.push(baseline);
      counted = true;
      if (font === `/${name}` && string.startsWith("<") && !string.startsWith("<<")) {
        block.at.push(block.text === null ? null : bare(block.text).length);
        block.runs.push(styles.length);
        block.marks.push({ run: styles.length });
        styles.push(null);
        if (block.text !== null) block.text += String.fromCharCode(...codeUnits(string.slice(1, -1)));
      } else if (standard.has(font) || extended.has(font)) {
        const face = standard.get(font) ?? extended.get(font), latin = !standard.has(font);
        block.marks.push({ style: { bold: /Bold/u.test(face), italic: /Oblique|Italic/u.test(face) } });
        const letter = (code) => (latin && code >= 128 ? String.fromCharCode(code + 0x80) : code >= 128 && code < 160 ? winAnsiHigh[code - 128] : String.fromCharCode(code));
        if (block.text !== null) block.text += stringBytes(string).map(letter).join("");
      } else block.text = null;
    }
    if (/^[A-Za-z'"*]/u.test(word) && !/^(true|false|null)$/u.test(word)) operands.length = 0;
    else operands.push({ word });
  }
  for (const block of blocks) {
    block.text = block.text === null ? null : bare(block.text);
    block.inParts = new Set(block.objects).size < block.objects.length;
    delete block.objects;
    block.marks.forEach((mark, index) => {
      if (!("run" in mark)) return;
      const near = block.marks.slice(0, index).findLast((one) => "style" in one) ?? block.marks.slice(index).find((one) => "style" in one);
      if (near) styles[mark.run] = near.style;
    });
    delete block.marks;
  }
  return { blocks, styles };
}

/** A column's letters ("A", "AB") as its number from 0. */
const columnNumber = (letters) => [...letters.toUpperCase()].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0) - 1;

/** The text a base64 answer of the engine holds. */
const decoded = (answer) => new TextDecoder().decode(Uint8Array.from(atob(answer?.base64 ?? ""), (char) => char.charCodeAt(0)));

/**
 * The cells of the engine's HTML of the active sheet, whose table holds one
 * row for each shown row of the used range (from row `top`, column `first`,
 * both from 0), every column from its first: each cell with text, with its
 * row (counted as if no row were hidden, so the cell stands up to the hidden
 * rows' count further down), column, text without white space and style;
 * and how many rows the table has. A merged cell stands at its first column
 * and row.
 */
export function htmlCells(html, first, top) {
  const table = new DOMParser().parseFromString(html, "text/html").querySelector("table");
  const cells = [], taken = new Map();
  for (const [index, row] of [...(table?.rows ?? [])].entries()) {
    let column = 0;
    for (const cell of row.cells) {
      while (taken.get(index)?.has(column)) column += 1;
      const across = Math.max(1, cell.colSpan || 1), down = Math.max(1, cell.rowSpan || 1);
      for (let below = 1; below < down; below += 1) {
        const set = taken.get(index + below) ?? new Set();
        for (let at = column; at < column + across; at += 1) set.add(at);
        taken.set(index + below, set);
      }
      const text = bare(cell.textContent ?? ""), style = cell.getAttribute("style") ?? "";
      if (text) {
        cells.push({ row: top + index, column: first + column, text,
          style: { bold: /font-weight:\s*(bold|[6-9]00)/u.test(style), italic: /font-style:\s*(italic|oblique)/u.test(style) } });
      }
      column += across;
    }
  }
  return { cells, rows: table?.rows.length ?? 0 };
}

/**
 * The cells of each sheet of the engine's workbook as JSON, by sheet name:
 * each with its row and column (from 0), text without white space and style;
 * those of hidden rows and columns left out, as they don't print. A formula's
 * cell holds what it gives. A number's text is its plain digits, which its
 * format may print otherwise, so it only helps tell rows apart (`number`).
 */
export function workbookCells(json) {
  const styles = (json?.styles?.styles ?? []).map((style) => ({ bold: Boolean(style?.font?.bold), italic: Boolean(style?.font?.italic) }));
  const hidden = (lines) => new Set(Object.entries(lines ?? {}).filter(([, line]) => line?.hidden).map(([index]) => Number(index)));
  const sheets = new Map();
  for (const sheet of json?.sheets ?? []) {
    const rows = hidden(sheet.rows), columns = hidden(sheet.cols), cells = [];
    for (const band of Object.values(sheet.cells?.bands ?? {})) {
      for (const [row, line] of Object.entries(band?.rows ?? {})) {
        if (rows.has(Number(row))) continue;
        for (const [column, cell] of Object.entries(line ?? {})) {
          const { t: kind, v: value } = cell?.value ?? {}, number = kind === "Number" && Number.isFinite(value);
          const text = kind === "Text" ? bare(String(value ?? "")) : number ? String(value) : "";
          if (text && !columns.has(Number(column))) {
            cells.push({ row: Number(row), column: Number(column), text, style: styles[cell.style] ?? { bold: false, italic: false }, number });
          }
        }
      }
    }
    sheets.set(String(sheet.name), cells);
  }
  return sheets;
}

/**
 * What the engine says of the PDF's `count` pages: the sheet, columns and
 * rows each prints, and the cells of the sheets that pages with runs still
 * open (`open`, by page) print — from the HTML of the active sheet where
 * they are all of it, else from the workbook's JSON; null when its pages
 * aren't these. Asked only of the engine's own reading calls, which leave
 * the workbook as it is.
 */
export async function readWorkbook(control, count, open) {
  const matches = (preview) => preview?.pages === count && preview.pageList?.length === count;
  let preview = await control.request("file.printPreview", {});
  if (!matches(preview)) preview = await control.request("file.printPreview", { sheets: "all" });
  const workbook = await control.request("document.inspect", {});
  if (!matches(preview) && workbook?.selection) preview = await control.request("file.printPreview", { range: workbook.selection });
  if (!matches(preview)) return null;
  const pages = preview.pageList, active = workbook?.sheets?.[workbook.activeSheet];
  const needed = new Set(pages.filter((_, index) => open[index]).map((page) => page.sheet));
  if (!active || [...needed].some((name) => name !== active.name)) {
    return { pages, sheets: workbookCells(JSON.parse(decoded(await control.request("file.saveBytes", { format: "json" })))), slack: 0 };
  }
  const used = /^\$?([A-Z]+)\$?(\d+)(?::\$?[A-Z]+\$?(\d+))?$/iu.exec(active.usedRange ?? "");
  if (!used) return null;
  const top = Number(used[2]) - 1, { cells, rows } = htmlCells(decoded(await control.request("file.saveBytes", { format: "html" })), columnNumber(used[1]), top);
  // The rows the table leaves out, hidden: as many as the used range has more than it.
  return { pages, sheets: new Map([[active.name, cells]]), slack: Math.max(0, Number(used[3] ?? used[2]) - top - rows) };
}

/**
 * How well `block`'s line fits the row of a cell it may be, `candidate`:
 * how many of the line's blocks the row's texts, in column order, hold in
 * order — a block with a run still open must be there, another may be
 * missing (a number, or one the engine prints as "###") — with the block on
 * that cell; -1 where it doesn't fit.
 */
function fit(line, block, row, candidate, styles) {
  let at = 0, placed = null, matched = 0;
  for (const one of line) {
    let found = at;
    while (found < row.length && row[found].text !== one.text) found += 1;
    if (found === row.length) {
      if (one.runs.some((run) => styles[run] === null)) return -1;
      continue;
    }
    if (one === block) placed = row[found];
    matched += 1;
    at = found + 1;
  }
  return placed === candidate ? matched : -1;
}

/**
 * The style the cells a block may be give it: the one they share, else that
 * of the ones whose rows its line (the blocks of text drawn at its height)
 * fits best; undefined where that isn't one.
 */
function styleOf(line, block, candidates, rows, styles) {
  let chosen = candidates;
  if (new Set(candidates.map(({ style }) => keyOf(style))).size > 1) {
    const fits = candidates.map((cell) => ({ cell, score: fit(line, block, rows.get(cell.row) ?? [], cell, styles) }));
    // The best score by a loop: spread into Math.max, tens of thousands of cells of one text overflow an engine's argument limit.
    let best = -1;
    for (const { score } of fits) if (score > best) best = score;
    chosen = best < 0 ? [] : fits.filter(({ score }) => score === best).map(({ cell }) => cell);
  }
  return new Set(chosen.map(({ style }) => keyOf(style))).size === 1 ? chosen[0].style : undefined;
}

/** The cells of `sorted`, in row order, whose rows are from `from` to `to`: found by halving, not by reading them all. */
function inRows(sorted, from, to) {
  const first = (row) => {
    let low = 0, high = sorted.length;
    while (low < high) {
      const middle = (low + high) >> 1;
      if (sorted[middle].row < row) low = middle + 1;
      else high = middle;
    }
    return low;
  };
  return from > to ? [] : sorted.slice(first(from), first(to + 1));
}

/**
 * The styles of the runs a page's own text leaves open, from the workbook
 * the engine describes (readWorkbook): each block takes that of the cells of
 * its text in its page's sheet and columns — first those of the rows the
 * page prints (up to the workbook's `slack` rows before them), then any, as
 * a row printed atop every page. The work grows with the cells a print
 * holds, not with how often a text repeats down the sheet: a page reads only
 * the cells of its own rows, and what a line gets from the whole sheet is
 * worked out once for each such line.
 */
export function weighFromWorkbook(pages, { pages: printed, sheets, slack }) {
  const spans = new Map();
  pages.forEach(({ blocks, styles }, index) => {
    const page = printed[index], cells = sheets.get(page?.sheet);
    const span = /^([A-Z]+):([A-Z]+)$/iu.exec(page?.columns ?? ""), rows = /^(\d+):(\d+)$/u.exec(page?.rows ?? "");
    if (!cells || !span || !styles.includes(null)) return;
    // The cells of each text in the page's columns in row order, and the rows they make, once for each sheet and span of columns.
    const key = `${span[1]}:${span[2]}!${page.sheet}`.toUpperCase();
    if (!spans.has(key)) {
      const [from, to] = [columnNumber(span[1]), columnNumber(span[2])], where = new Map(), lines = new Map();
      for (const cell of cells) {
        if (cell.column < from || cell.column > to) continue;
        if (!cell.number && !where.has(cell.text)) where.set(cell.text, []);
        if (!cell.number) where.get(cell.text).push(cell);
        if (!lines.has(cell.row)) lines.set(cell.row, []);
        lines.get(cell.row).push(cell);
      }
      for (const line of lines.values()) line.sort((a, b) => a.column - b.column);
      for (const same of where.values()) if (same.some((cell, at) => at && cell.row < same[at - 1].row)) same.sort((a, b) => a.row - b.row);
      spans.set(key, { where, lines, settled: new Map() });
    }
    const { where, lines, settled } = spans.get(key);
    const [from, to] = rows ? [Number(rows[1]) - 1 - slack, Number(rows[2]) - 1] : [0, -1];
    // The page's lines: its blocks with text, by the height they are drawn at.
    const heights = new Map();
    for (const one of blocks) {
      if (!one.text) continue;
      if (!heights.has(one.top)) heights.set(one.top, []);
      heights.get(one.top).push(one);
    }
    for (const block of blocks) {
      if (!block.text || !block.runs.some((run) => styles[run] === null)) continue;
      const candidates = where.get(block.text) ?? [], line = heights.get(block.top);
      const own = inRows(candidates, from, to);
      let style = own.length ? styleOf(line, block, own, lines, styles) : undefined;
      if (style === undefined) {
        // What the whole sheet's cells of the text say depends only on the line's texts, which of them still have
        // runs open, and which one is the block: the same line on another page (a title row atop each) is not read again.
        const said = line.map((one) => `${one === block ? ">" : ""}${one.runs.some((run) => styles[run] === null) ? 1 : 0}${one.text}`).join("\u0000");
        if (!settled.has(said)) settled.set(said, styleOf(line, block, candidates, lines, styles));
        style = settled.get(said);
      }
      if (style === undefined) continue;
      for (const run of block.runs) if (styles[run] === null) styles[run] = style;
    }
  });
}

/**
 * The styles of the runs of the cells formatted in part — one word bold, the
 * next not —, which the engine prints one text object each, so that a run of
 * Chinese-collection letters can't take its style from the text beside it:
 * each takes that of the string's run it is part of (the engine's workbook
 * JSON, `rich_strings`: each string formatted in part with its runs — each
 * run's text and the font it states, or none, which is the cell's and leaves
 * the run as it was — and the cells that hold it). Asked of the engine only
 * where a page has such a cell.
 */
export async function weighRichRuns(pages, control) {
  if (!control || !pages.some(({ blocks }) => blocks.some((block) => block.inParts && block.text))) return;
  const json = JSON.parse(decoded(await control.request("file.saveBytes", { format: "json" })));
  const strings = new Map();
  for (const { runs = [] } of Array.isArray(json?.rich_strings) ? json.rich_strings : []) {
    const text = bare(runs.map((run) => run.text ?? "").join(""));
    // Two strings of one text but for their spaces, formatted otherwise, can't tell a block which is its own.
    const had = strings.get(text);
    strings.set(text, had === undefined || (had !== null && JSON.stringify(had) === JSON.stringify(runs)) ? runs : null);
  }
  for (const { blocks, styles } of pages) {
    for (const block of blocks) {
      const runs = block.inParts && block.text ? strings.get(block.text) : null;
      if (!runs) continue;
      // Each run's end in the string's text without its spaces, and the style it states.
      let end = 0;
      const ends = runs.map((run) => ({ end: (end += bare(run.text ?? "").length), font: run.font }));
      block.runs.forEach((run, index) => {
        const font = ends.find((one) => block.at[index] < one.end)?.font;
        if (font) styles[run] = { bold: Boolean(font.bold), italic: Boolean(font.italic) };
      });
    }
  }
}
