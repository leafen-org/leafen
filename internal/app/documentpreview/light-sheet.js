// The light view of a sheet (light.js showLight): an Excel or CSV file drawn as a sheet.
import { script } from "./light.js";
import { bookLooks, looksFromRight, markFormats, partText } from "./light-looks.js";
import { bookOf, digitWidth, sheetFormats, sheetParts, showUnreadable } from "./light-sheet-book.js";
import { afterFrame, sheetGrid } from "./light-sheet-grid.js";
import { copiesCells } from "./light-sheet-copied.js";
import { linkOf } from "./light-sheet-links.js";
import { saysMore } from "./light-sheet-parts.js";
import { readyMore } from "./light-ready.js";
import { namesOf, rangeOf, rowsOf, sortedSheet } from "./light-sheet-tools.js";

// A sheet drawn: a 40px formula bar — the
// chosen cell's name in an 80px box, an italic "fx" and the cell's formula or value —, over a grid to the window's
// edges past the used cells (letters and numbers on the page's color, white cells, the file's widths and heights,
// from A1), the chosen cell outlined with its letter and number lit, and an Excel file's 30px bar under it: ◀ ▶ for
// the sheet before and after, and the sheets. A CSV file, one sheet, has no bar. The sheet's zoom is the page's to
// show (Leafen's preview window's head, the Office Editor's bar above the view), which sets it (zoomTo); an embed
// stays at 100%.
// A sheet the office or the drive shows (`office`, or the drive's root) is drawn the office's way: its words and
// its rows' heights (sheetGrid's google). A page that shows a sheet as a drive's preview does (data-extent="used"
// on the root) has the grid end with the cells the sheet uses, a formatted one among them, or with F and 20 where
// those end before, its numbers and letters in a preview's sizes (light.css), and a column the file doesn't size
// its eight letters and their margins, which Excel makes wider, to a round number of pixels.
const USED_COLUMN_CHARS = 8;
const ZOOM_MIN = 0.5;
const ZOOM_MAX = 4;

// A sheet's sizes as Excel counts them, in an embed and full screen alike: a column w wide in the file is
// trunc((256w + trunc(128/d)) / 256 · d) pixels for d the widest
// digit of the file's own face (Calibri 11pt: 7, so 5 is 35px and 20 is 140px; a CSV file reads as Calibri 11pt,
// as Excel opens one), and a row h points tall is round(h · 4/3) pixels. A column or row the file doesn't size is
// its sheet's default width or height, or Excel's 8.43 characters (64px in Calibri 11pt) and 15pt (20px), whether
// or not a stand-in font has loaded when it measures.
const DEFAULT_COLUMN_CHARS = 8.43;
const DEFAULT_ROW_POINTS = 15;
// charsWide is the file width of a column that shows n digits, its cell margins (5px) included.
const charsWide = (n, digit) => Math.trunc((n * digit + 5) / digit * 256) / 256;

export async function showXLSX(data, say, root, tabs, csvName = null, office = false, region = null) {
  await script("xlsx-0.20.3/xlsx.full.min.js");
  const XLSX = globalThis.XLSX;
  const book = await bookOf(XLSX, data, csvName !== null, region);
  // Reading the file is one long piece of work and drawing the sheet another: a frame is shown between the two.
  await afterFrame();
  const names = book ? book.SheetNames.filter((name, index) => !book.Workbook?.Sheets?.[index]?.Hidden) : [];
  // The page reads the hidden sheets' names, in the workbook's order, from the root (a viewer's list of hidden
  // sheets) once the workbook is read; a very hidden sheet, which a workbook's own list of hidden sheets leaves
  // out, isn't among them.
  root.dataset.hiddenSheets = JSON.stringify(book ? book.SheetNames.filter((name, index) => book.Workbook?.Sheets?.[index]?.Hidden === 1) : []);
  const digit = digitWidth(book && csvName === null ? book.Styles?.Fonts?.[0] : null);
  const parts = book && csvName === null ? sheetParts(book) : new Map();
  const formats = sheetFormats(book, parts);
  // An Excel file's cells drawn in their formats (light-looks.js); a CSV file's in the sheet's own.
  const looks = book && csvName === null ? bookLooks(book) : null;
  // A drive's preview sets a point of the file's letters as a pixel (light-sheet-rows.js).
  if (looks && root.dataset.extent === "used") lettersAsPixels(looks);
  const marked = new Set(book?.marked);
  // Each cell's format is read from its sheet's part the first time the sheet is drawn, or a chart is of its cells.
  const marks = (name) => {
    if (!looks || marked.has(name) || !book.Sheets[name]?.["!data"]) return;
    marked.add(name);
    markFormats(XLSX, book.Sheets[name]["!data"], partText(book, parts.get(name) ?? ""), book, region);
  };
  // What stands on the cells and what rules give them are drawn by what only a workbook with some of it loads.
  const more = looks && names.some((name) => saysMore(book, parts.get(name) ?? "")) ? await readyMore() : null;
  const sizes = (name) => ({
    digit,
    columnWidth: formats.get(name)?.columnWidth ?? charsWide(root.dataset.extent === "used" ? USED_COLUMN_CHARS : DEFAULT_COLUMN_CHARS, digit),
    rowPoints: formats.get(name)?.rowPoints ?? DEFAULT_ROW_POINTS,
    rowsFixed: formats.get(name)?.rowsFixed ?? false,
    stays: formats.get(name)?.stays,
  });
  root.classList.add("xlsx");
  const cellName = Object.assign(document.createElement("input"), { className: "cellName", readOnly: true, tabIndex: -1 });
  const fx = Object.assign(document.createElement("i"), { className: "fx", textContent: "fx" });
  fx.setAttribute("aria-hidden", "true");
  const cellValue = Object.assign(document.createElement("input"), { className: "cellValue", readOnly: true, placeholder: say.pickCell });
  const bar = Object.assign(document.createElement("div"), { className: "formula" });
  bar.append(cellName, fx, cellValue);
  const grid = Object.assign(document.createElement("div"), { className: "grid", tabIndex: 0 });
  const note = Object.assign(document.createElement("p"), { className: "note", hidden: true });
  root.replaceChildren(bar, note, grid);
  // A formula the file keeps no value of is worked out once the sheet is drawn, by what only such a workbook loads.
  let drawnFirst = null;
  const worked = new Promise((done) => (drawnFirst = done)).then(async () => {
    if (!book || csvName !== null || !book.SheetNames.some((name) => book.Sheets[name]?.["!data"]?.some((row) => row?.some((cell) => cell?.t === "z" && cell.f)))) return new Set();
    return (await import("./light-sheet-formulas.js")).workOut(XLSX, book, parts, marked, region);
  }).catch(() => new Set());
  const moreOf = more?.sheetsMore({ XLSX, book, parts, region, say, grid, note, marks, marked, worked });

  // A CSV file, one sheet, has no bar under it.
  tabs.hidden = csvName !== null;
  tabs.removeAttribute("role");
  // ◀ ▶ move the row of sheets along when it is wider than the bar; they don't change the sheet.
  const step = (text, by) => {
    const button = Object.assign(document.createElement("button"), { type: "button", className: "step", textContent: text });
    button.setAttribute("aria-label", by < 0 ? say.sheetsLeft : say.sheetsRight);
    // The tabs run as the screen reads: from the right in Arabic, where they go on to the left.
    const ahead = () => (getComputedStyle(list).direction === "rtl" ? -by : by);
    button.addEventListener("click", () => list.scrollBy({ left: ahead() * list.clientWidth * 0.8, behavior: "smooth" }));
    return button;
  };
  const before = step("◀", -1);
  const after = step("▶", 1);
  const list = Object.assign(document.createElement("div"), { className: "tabs" });
  list.setAttribute("role", "tablist");
  const buttons = names.map((name) => {
    const button = Object.assign(document.createElement("button"), { type: "button", textContent: name });
    button.setAttribute("role", "tab");
    button.addEventListener("click", () => open(name));
    return button;
  });
  list.append(...buttons);
  tabs.replaceChildren(...(csvName !== null ? [] : [before, after, list]));

  let view = null;
  let onIt = null;
  let zoom = 1;
  const zoomTo = (value) => {
    zoom = Math.min(ZOOM_MAX, Math.max(ZOOM_MIN, Math.round(value * 100) / 100));
    view?.zoom(zoom);
  };
  const choose = (place) => {
    cellName.value = place ? XLSX.utils.encode_cell(place) : "";
    cellValue.value = place?.formula ?? place?.text ?? "";
    // The bar sets a formula in a fixed-width bold face and a value as the bar's own words.
    cellValue.classList.toggle("formulaText", Boolean(place?.formula));
    onIt?.chosen(place);
  };
  const open = (name) => {
    if (!name) return;
    buttons.forEach((button, index) => button.setAttribute("aria-selected", String(names[index] === name)));
    view?.stop();
    onIt?.stop();
    marks(name);
    shown = name;
    // A sheet the file has from the right: its first column and its rows' numbers at the right, whatever the screen reads.
    const fromRight = Boolean(formats.get(name)?.fromRight);
    if (fromRight) grid.dir = "rtl";
    else grid.removeAttribute("dir");
    const [sided, used] = [fromRight && looks ? looksFromRight(looks) : looks, root.dataset.extent === "used"];
    const [size, folded] = [sizes(name), folding?.(name)];
    onIt = moreOf?.(name, sheetShown(), { folded, wide: size.columnWidth * digit, tall: size.rowPoints * 4 / 3 }) ?? null;
    view = sheetGrid(XLSX, sheetShown(), say, grid, choose, { ...size, ...onIt }, sided, used, folded, office || used);
    onIt?.over(view);
    // What a page asks of the sheet shown: the sheet is drawn only as far as it was scrolled, so the page looks in
    // what it holds (find, and holds: whether any cell has words), has a cell drawn to show it (reach), and shows
    // where a cell links (link). The cells chosen are told by the one chosen first, the range they are and their words.
    const [mine, over] = [view, onIt];
    const drawUsed = async (atOnce) => {
      await mine.drawUsed(atOnce);
      await over?.drawAll?.();
    };
    root.sheetRead = { find: view.find, cell: view.cell, reach: view.reach, holds: view.holds, drawUsed, drawOver: () => over?.drawAll?.(), chosen: view.chosen, range: view.range, copied: view.copied,
      link: (r, c) => linkOf(XLSX, book, sheetShown(), shown, r, c) };
    view.zoom(zoom);
    choose(null);
    grid.scrollTo(0, 0);
  };
  // What one who reads does to the workbook on their screen alone (light-sheet-tools.js): a sheet sorted by the
  // chosen cell's column (false where it can't be), a named range gone to and chosen, its cells' values.
  let shown = null;
  let folding = null;
  const sorted = new Map();
  const sheetShown = () => sorted.get(shown) ?? book?.Sheets[shown];
  root.bookRead = {
    names: () => namesOf(book), rows: () => rowsOf(XLSX, sheetShown()),
    sort(c, descending) {
      const [order, was] = [sortedSheet(XLSX, book?.Sheets[shown], c, descending), view.chosen()];
      if (!order) return false;
      sorted.set(shown, order);
      open(shown);
      // The cell chosen stays chosen, as the original keeps the selection where it was.
      if (was) view.choose(was.r, was.c);
      return true;
    },
    go(ref) {
      const range = rangeOf(XLSX, ref);
      if (!range || !names.includes(range.sheet)) return false;
      if (range.sheet !== shown) open(range.sheet);
      view.reach(range.to.r, range.to.c);
      return Boolean(view.choose(range.from.r, range.from.c, range.to));
    },
    // Each sheet drawn with the rows `kept` names for it alone, the others folded into lines `words` says the number
    // of; a sheet it names none for, or every one once it is null, with all its rows.
    async fold(kept, words) {
      const { foldedRows } = kept ? await import("./light-sheet-folds.js") : {};
      folding = kept ? (name) => kept.has(name) && ((rows, ws) => foldedRows(rows, kept.get(name), ws, words)) : null;
      open(shown);
    },
  };
  // A workbook that can't be read keeps the sheet's frame and its bar with no sheets, round its notice.
  if (!book) showUnreadable(grid, say);
  if (office) copiesCells(root, () => view?.copied());
  open(names[0]);
  void afterFrame().then(drawnFirst);
  void worked.then((given) => given.size && view?.redraw?.((r) => sheetShown()?.["!data"]?.[r]?.some((cell) => given.has(cell))));
  return { zoomTo };
}

/** Has every format's letters a pixel for each of their points. */
function lettersAsPixels(looks) {
  for (const look of [looks.base, ...looks.looks]) {
    const css = look?.font.css;
    if (css?.fontSize?.endsWith("pt")) css.fontSize = `${css.fontSize.slice(0, -2)}px`;
  }
}
