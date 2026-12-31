import { printRules } from "./printRules";

/**
 * The widths of a printable export's tables on paper. A database's table
 * prints as wide as its place with each column its share of the width on
 * screen, and a simple table's column no narrower than on screen: with many
 * columns, a database's were each a few letters wide, a date broken in four
 * lines, and a simple table's last ones ran off the paper. A table one of
 * whose columns is narrower than its longest word, or that is wider than its
 * place, is given widths here: each column its longest word's at least, the
 * rest shared as before, and where the words alone don't fit side by side,
 * that table's letters made smaller until they do. The words are measured
 * again at each size they come to, and as large as they print: a Mac sets
 * small letters further apart, and by their width at the first size every
 * word of a wide table lost its last letter to the next line. Every column
 * prints. Any other table is left as it is.
 *
 * A table's place is on the sheet, so this runs with the document loaded and
 * its sheet known (printExportDocument.ts).
 */

const TABLES = "table.collection-content, table.simple-table";
const FITTED = "fitted-to-paper";

/** The widest a word holds its column to, in the table's letters: an address or unspaced writing longer than that breaks. */
const WORD_EMS = 10;

/** The smallest a table's letters go, about 5pt on paper; past it the longest words break, so every column still prints. */
const LEAST_FONT_PX = 7;

/** How often a table's letters are made smaller at the most, and by how much more than their words are too wide by after the first time. */
const SIZES = 6, A_BIT_MORE = 0.99;

/** How the columns' longest words are found: each column no wider than what can't break, words of Korean kept whole. */
const BY_WORDS = `:is(${TABLES}){table-layout:auto!important;width:0!important}:is(${TABLES}) col{width:auto!important}` +
  `:is(${TABLES}) :is(th,td){min-width:0!important;word-break:keep-all!important;overflow-wrap:normal!important}`;

/** A fitted table's words break where a word ends, or anywhere in one longer than its column, an option's too. */
const FITTED_RULES = `table.${FITTED}{width:100%;table-layout:fixed}` +
  `table.${FITTED} :is(th,td){min-width:0;word-break:keep-all;overflow-wrap:anywhere}table.${FITTED} .selected-value{white-space:pre-wrap}`;

const sumOf = (widths: readonly number[]) => widths.reduce((sum, width) => sum + width, 0);

/**
 * Columns' widths in their place: words are the least each takes, shares how
 * much of the rest it takes beside the others. Where the words alone take
 * more than the place, the widest give up what is too much and the others
 * keep their words whole.
 */
export function columnWidths(shares: readonly number[], words: readonly number[], place: number): number[] {
  if (sumOf(words) >= place) {
    let rest = place, widest = Infinity;
    const narrow = [...words].sort((one, other) => one - other);
    for (const [index, width] of narrow.entries()) {
      widest = rest / (narrow.length - index);
      if (width > widest) break;
      rest -= width;
    }
    return words.map((width) => Math.min(width, widest));
  }
  const held = new Set<number>();
  for (;;) {
    const open = shares.map((_, index) => index).filter((index) => !held.has(index));
    const rest = place - sumOf(words.filter((_, index) => held.has(index)));
    const among = open.reduce((sum, index) => sum + shares[index], 0);
    const width = (index: number) => among > 0 ? (shares[index] / among) * rest : rest / open.length;
    const narrow = open.filter((index) => width(index) < words[index]);
    if (narrow.length === 0) return shares.map((_, index) => held.has(index) ? words[index] : width(index));
    for (const index of narrow) held.add(index);
  }
}

const widthsOf = (table: HTMLTableElement, zoom: number) => Array.from(table.rows[0]?.cells ?? [], (cell) => cell.getBoundingClientRect().width / zoom);

function innerWidth(element: Element, view: Window) {
  const style = view.getComputedStyle(element);
  return element.clientWidth - parseFloat(style.paddingInlineStart) - parseFloat(style.paddingInlineEnd);
}

/** How many of a box's pixels one of the document's is, by the scale it prints at: some browsers tell a box's as it is drawn, others as the document has it. */
function boxZoom(printed: Document) {
  const box = printed.createElement("div");
  box.style.cssText = "display:block;box-sizing:border-box;width:100px;height:0;padding:0;border:0";
  printed.body.append(box);
  const { width } = box.getBoundingClientRect();
  box.remove();
  return width > 0 ? width / 100 : 1;
}

/** Fits the document's tables to a sheet whose printable area is sheetWidth of the document's own pixels wide. */
export function fitPrintedTables(printed: Document, sheetWidth: number) {
  const view = printed.defaultView;
  const tables = Array.from(printed.querySelectorAll<HTMLTableElement>(TABLES)).filter((table) => table.rows[0]?.cells.length);
  if (!view || tables.length === 0) return;
  const paper = `${printRules(printed)}\nbody{width:${sheetWidth}px!important;max-width:none!important;margin:0!important}`;
  const measuring = printed.createElement("style");
  printed.head.append(measuring);
  // Each table's place is what is there without it: one wider than its place widens a callout or a list around it.
  measuring.textContent = `${paper}\n:is(${TABLES}){display:none!important}`;
  const zoom = boxZoom(printed), places = tables.map((table) => innerWidth(table.parentElement ?? printed.body, view));
  measuring.textContent = paper;
  const drawn = tables.map((table) => widthsOf(table, zoom));
  const lettersOf = (table: HTMLTableElement) => parseFloat(view.getComputedStyle(table).fontSize);
  // The size asked for: Safari draws letters that come out under 9px of the screen's larger, but where less than that is asked for.
  const letters = tables.map(lettersOf);
  measuring.textContent = `${paper}\n${BY_WORDS}`;
  const wordsOf = (table: HTMLTableElement) => widthsOf(table, zoom).map((width) => Math.min(Math.ceil(width) + 1, WORD_EMS * lettersOf(table)));
  const words = tables.map(wordsOf);
  const fitted = tables.map((_, index) => index).filter((index) => {
    const wide = sumOf(drawn[index]) > places[index] + 1;
    return places[index] > 0 && (wide || drawn[index].some((width, column) => width < words[index][column] - 1));
  });
  // Those whose words are too wide, all made smaller together and measured after, till they fit.
  const tooWide = (index: number) => sumOf(words[index]) > places[index] && letters[index] > LEAST_FONT_PX;
  for (let size = 0, wide = fitted.filter(tooWide); size < SIZES && wide.length > 0; size += 1, wide = wide.filter(tooWide)) {
    for (const index of wide) {
      const smaller = (places[index] / sumOf(words[index])) * (size > 0 ? A_BIT_MORE : 1);
      letters[index] = Math.max(LEAST_FONT_PX, letters[index] * smaller);
      tables[index].style.fontSize = `${letters[index]}px`;
    }
    for (const index of wide) words[index] = wordsOf(tables[index]);
  }
  measuring.remove();
  if (fitted.length === 0) return;

  for (const index of fitted) {
    const table = tables[index], place = places[index];
    const columns = printed.createElement("colgroup");
    for (const width of columnWidths(drawn[index], words[index], place)) {
      const column = printed.createElement("col");
      column.style.width = `${(width / place) * 100}%`;
      columns.append(column);
    }
    table.querySelectorAll(":scope > colgroup").forEach((group) => group.remove());
    table.prepend(columns);
    table.classList.add(FITTED);
  }
  const rules = printed.createElement("style");
  rules.textContent = FITTED_RULES;
  printed.head.append(rules);
}
