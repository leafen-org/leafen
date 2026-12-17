// The light view of a sheet (light.js showLight): an Excel or CSV file drawn as a sheet.
import { script } from "./light.js";
import { bookLooks, dressCell, markFormats, partText, placeWords } from "./light-looks.js";
import { digitWidth, sheetFormats, sheetParts } from "./light-sheet-book.js";
import { namesOf, rangeOf, rowsOf, sortedSheet } from "./light-sheet-tools.js";

// A sheet reaches as far as Excel's, every row drawn; its rows and columns are drawn
// as the grid's view comes to them.
const SHEET_ROWS = 1048576;
const SHEET_COLUMNS = 16384;

// A sheet drawn: a 40px formula bar — the
// chosen cell's name in an 80px box, an italic "fx" and the cell's formula or value —, over a grid to the window's
// edges past the used cells (letters and numbers on the page's color, white cells, the file's widths and heights,
// from A1), the chosen cell outlined with its letter and number lit, and an Excel file's 30px bar under it: ◀ ▶ for
// the sheet before and after, and the sheets. A CSV file, one sheet, has no bar. The sheet's zoom is the page's to
// show (Leafen's preview window's head, the Office Editor's bar above the view), which sets it (zoomTo); an embed
// stays at 100%.
const NUMBERS_PX = 50;
const LETTERS_PX = 22;
// How long a turn of drawing the rows and columns past the view takes at most, in milliseconds (sheetGrid's drawAhead).
const SLICE_MS = 6;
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
const columnPixels = (width, digit) => Math.trunc((256 * width + Math.trunc(128 / digit)) / 256 * digit);
const rowPixels = (points) => Math.round(points * 4 / 3);

export async function showXLSX(data, say, root, tabs, csvName = null) {
  await script("xlsx-0.20.3/xlsx.full.min.js");
  const XLSX = globalThis.XLSX;
  const book = readBook(XLSX, data, csvName !== null);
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
  const marked = new Set();
  const sizes = (name) => ({
    digit,
    columnWidth: formats.get(name)?.columnWidth ?? charsWide(DEFAULT_COLUMN_CHARS, digit),
    rowPoints: formats.get(name)?.rowPoints ?? DEFAULT_ROW_POINTS,
  });
  root.classList.add("xlsx");
  const cellName = Object.assign(document.createElement("input"), { className: "cellName", readOnly: true, tabIndex: -1 });
  const fx = Object.assign(document.createElement("i"), { className: "fx", textContent: "fx" });
  fx.setAttribute("aria-hidden", "true");
  const cellValue = Object.assign(document.createElement("input"), { className: "cellValue", readOnly: true, placeholder: say.pickCell });
  const bar = Object.assign(document.createElement("div"), { className: "formula" });
  bar.append(cellName, fx, cellValue);
  const grid = Object.assign(document.createElement("div"), { className: "grid", tabIndex: 0 });
  root.replaceChildren(bar, grid);

  // A CSV file, one sheet, has no bar under it.
  tabs.hidden = csvName !== null;
  tabs.removeAttribute("role");
  // ◀ ▶ move the row of sheets along when it is wider than the bar; they don't change the sheet.
  const step = (text, by) => {
    const button = Object.assign(document.createElement("button"), { type: "button", className: "step", textContent: text });
    button.setAttribute("aria-label", by < 0 ? say.sheetsLeft : say.sheetsRight);
    button.addEventListener("click", () => list.scrollBy({ left: by * list.clientWidth * 0.8, behavior: "smooth" }));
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
  };
  const open = (name) => {
    if (!name) return;
    buttons.forEach((button, index) => button.setAttribute("aria-selected", String(names[index] === name)));
    view?.stop();
    // Each cell's format is read from its sheet's part the first time the sheet is drawn.
    if (looks && !marked.has(name) && book.Sheets[name]?.["!data"]) {
      marked.add(name);
      markFormats(XLSX, book.Sheets[name]["!data"], partText(book, parts.get(name) ?? ""));
    }
    shown = name;
    view = sheetGrid(XLSX, sorted.get(name) ?? book.Sheets[name], say, grid, choose, sizes(name), looks);
    // What a page asks of the sheet shown: the sheet is drawn only as far as it was scrolled, so the page looks in
    // what it holds (find, and holds: whether any cell has words), and has a cell drawn to show it (reach).
    root.sheetRead = { find: view.find, cell: view.cell, reach: view.reach, holds: view.holds, drawUsed: view.drawUsed, chosen: view.chosen };
    view.zoom(zoom);
    choose(null);
    grid.scrollTo(0, 0);
  };
  // What one who reads does to the workbook on their screen alone (light-sheet-tools.js): a sheet sorted by the
  // chosen cell's column (false where it can't be), a named range gone to and chosen, its cells' values.
  let shown = null;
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
  };
  // A workbook that can't be read keeps the sheet's frame and its bar with no sheets, round its notice.
  if (!book) showUnreadable(grid, say);
  open(names[0]);
  return { zoomTo };
}

// afterFrame settles in a task of its own once the next frame is shown, or after a tenth of a second where none is
// (a page out of sight draws no frames).
function afterFrame() {
  return new Promise((done) => {
    const late = setTimeout(done, 100);
    requestAnimationFrame(() => {
      clearTimeout(late);
      setTimeout(done);
    });
  });
}

// readBook reads an Excel or CSV file with SheetJS, or null when it can't be read as one. An Excel file must be a
// ZIP package: SheetJS would draw any other bytes as words in a sheet, where a person expects to be told the file
// can't be shown (a cut-off or a random-byte .xlsx file).
function readBook(XLSX, data, csv) {
  const bytes = new Uint8Array(data);
  if (!csv && !(bytes[0] === 0x50 && bytes[1] === 0x4b)) return null;
  try {
    // Stubs keep a formula cell whose file holds no value, its formula shown with nothing in the cell;
    // cellStyles keeps the file's column widths and row heights, and bookFiles its parts for sheetFormats.
    return XLSX.read(bytes, { type: "array", dense: true, cellFormula: true, sheetStubs: true, cellStyles: true, bookFiles: !csv, raw: csv });
  } catch {
    return null;
  }
}

// showUnreadable puts the notice of a sheet that can't be drawn in its grid, in an embed and the preview window
// alike, in any theme: on #f7f7f8, a red ⚠ 32% down, the words 46% down and the reason under them, each sized and
// placed from the grid's shorter side (light.css .grid.unreadable).
function showUnreadable(grid, say) {
  const line = (className, text) => Object.assign(document.createElement("p"), { className, textContent: text });
  // In its text form (U+FE0E), so a phone draws it in the notice's red rather than as a yellow emoji.
  const mark = line("mark", "⚠\uFE0E");
  mark.setAttribute("aria-hidden", "true");
  grid.replaceChildren(mark, line("title", say.unreadable), line("why", say.unreadableWhy));
  grid.classList.add("unreadable");
}

// sheetGrid draws one sheet into grid from A1 at its sizes, its cells in their formats (looks, an Excel file's),
// adds empty rows and columns as the grid's view needs them, and keeps the chosen cell; it tells choose the chosen
// cell's place and what the formula bar says for it.
function sheetGrid(XLSX, ws, say, grid, choose, sizes, looks) {
  if (!ws) {
    showUnreadable(grid, say);
    return { zoom() {}, stop() {}, find: () => [], cell: () => null, reach: () => null, holds: () => false, drawUsed: async () => {}, chosen: () => null, choose: () => null };
  }
  grid.classList.remove("unreadable");
  const range = ws["!ref"] ? XLSX.utils.decode_range(ws["!ref"]) : { e: { r: -1, c: -1 } };
  const allRows = range.e.r + 1;
  const allColumns = range.e.c + 1;
  const data = ws["!data"] ?? [];
  const covered = new Map();
  const spans = new Map();
  for (const merge of ws["!merges"] ?? []) {
    spans.set(`${merge.s.r},${merge.s.c}`, [merge.e.r - merge.s.r + 1, merge.e.c - merge.s.c + 1]);
    for (let r = merge.s.r; r <= merge.e.r; r += 1) for (let c = merge.s.c; c <= merge.e.c; c += 1) {
      if (r !== merge.s.r || c !== merge.s.c) covered.set(`${r},${c}`, `${merge.s.r},${merge.s.c}`);
    }
  }
  const table = document.createElement("table");
  const columns = document.createElement("colgroup");
  const numbersColumn = document.createElement("col");
  numbersColumn.style.width = `${NUMBERS_PX}px`;
  columns.append(numbersColumn);
  const head = table.createTHead().insertRow();
  head.append(document.createElement("th"));
  const body = table.createTBody();
  table.prepend(columns);
  const cells = new Map();
  let rowCount = 0;
  let columnCount = 0;
  // The table as wide as its columns, so each keeps its width whatever is in it; and as tall as its letters' row
  // and the rows drawn.
  let tableWidth = NUMBERS_PX;
  let tableHeight = LETTERS_PX;
  let zoom = 1;

  const columnPx = columnPixels(sizes.columnWidth, sizes.digit);
  const rowPx = rowPixels(sizes.rowPoints);
  // A cell's format, by the place its part names (markFormats), the first for one that names none; none for a
  // cell the sheet doesn't have.
  const lookOf = (r, c) => (looks && r >= 0 && c >= 0 && data[r]?.[c] ? looks.looks[data[r][c].xf ?? 0] ?? null : null);
  // The sheet's letters are those of its first format, which a cell's own stand over.
  const basePoints = looks?.base?.font.size ?? 11;
  if (looks?.base) Object.assign(table.style, looks.base.font.css);
  // A row the file gives no height of its own is as tall as its largest words stand in their cells (their line
  // 1.2 high and the 2px under it), or the sheet's rows' height where that is more.
  const grown = new Map();
  const wordsHeight = (r) => {
    if (!grown.has(r)) {
      let tallest = 0;
      for (const [c, value] of (data[r] ?? []).entries()) {
        if (!value || value.t === "z") continue;
        const points = lookOf(r, c)?.font.size ?? basePoints;
        tallest = Math.max(tallest, Math.round(points * 4 / 3 * 1.2 + 2));
      }
      grown.set(r, tallest);
    }
    return grown.get(r);
  };
  const columnWidth = (c) => {
    const column = ws["!cols"]?.[c];
    if (column?.hidden) return 0;
    return column?.width == null ? columnPx : columnPixels(column.width, sizes.digit);
  };
  const rowHeight = (r) => {
    const row = ws["!rows"]?.[r];
    return row?.hidden ? 0 : row?.hpt == null ? Math.max(rowPx, looks ? wordsHeight(r) : 0) : rowPixels(row.hpt);
  };
  // A cell with a formula holds something even where the file keeps no value of it.
  const empty = (r, c) => {
    const value = data[r]?.[c];
    return !covered.has(`${r},${c}`) && !spans.has(`${r},${c}`) && (!value || (value.t === "z" && !value.f));
  };
  // A cell's words sit at its foot and are cut at its edges, so a row keeps its height and a column its width; a
  // number too wide shows its end. Words run on over the empty cells after theirs, up to the next cell with
  // something in it, as Excel's do.
  const cell = (r, c) => {
    const td = document.createElement("td");
    const value = data[r]?.[c];
    const span = spans.get(`${r},${c}`);
    if (span) [td.rowSpan, td.colSpan] = span;
    const look = lookOf(r, c);
    if (looks) dressCell(td, look, lookOf(r, c - 1), lookOf(r - 1, c));
    let tall = 0;
    for (let i = 0; i < (span?.[0] ?? 1); i += 1) tall += rowHeight(r + i);
    // Its own letters, where its format's aren't the sheet's.
    if (look && look !== looks.base && ((value && value.t !== "z") || value?.f)) Object.assign(td.style, look.font.css);
    // A formula cell keeps its formula, which the view of formulas (the root's show-formulas, light.css) shows in
    // its place, cut at the same height as its words.
    if (value?.f) {
      td.dataset.formula = `=${value.f}`;
      td.style.setProperty("--formula-room", `calc(${tall}px - var(--grid-line))`);
    }
    if (value && value.t !== "z") {
      const words = Object.assign(document.createElement("span"), { textContent: value.w ?? (value.v == null ? "" : String(value.v)) });
      td.dataset.t = value.t;
      td.append(words);
      words.style.maxHeight = `calc(${tall}px - var(--grid-line))`;
      // Words placed in their cell or wrapped in it stay in it.
      const stays = look && (look.wrap || (look.horizontal && look.horizontal !== "left" && look.horizontal !== "general"));
      let room = 0;
      for (let next = c + 1; value.t === "s" && !span && !stays && words.textContent && next < SHEET_COLUMNS && empty(r, next) && room < 4096; next += 1) {
        room += columnWidth(next);
      }
      if (room) {
        words.style.maxWidth = `${columnWidth(c) - 3 + room}px`;
        td.classList.add("spill");
      }
      if (look) placeWords(words, look);
    }
    td.dataset.r = String(r);
    td.dataset.c = String(c);
    cells.set(`${r},${c}`, td);
    return td;
  };
  const addColumns = (count) => {
    for (; columnCount < count; columnCount += 1) {
      const c = columnCount;
      const column = document.createElement("col");
      column.style.width = `${columnWidth(c)}px`;
      columns.append(column);
      tableWidth += columnWidth(c);
      table.style.width = `${tableWidth}px`;
      const letter = document.createElement("th");
      letter.textContent = XLSX.utils.encode_col(c);
      head.append(letter);
      [...body.rows].forEach((row, r) => { if (!covered.has(`${r},${c}`)) row.append(cell(r, c)); });
    }
  };
  const addRows = (count) => {
    for (; rowCount < count; rowCount += 1) {
      const r = rowCount;
      const row = body.insertRow();
      row.style.height = `${rowHeight(r)}px`;
      tableHeight += rowHeight(r);
      const number = document.createElement("th");
      number.textContent = String(r + 1);
      row.append(number);
      for (let c = 0; c < columnCount; c += 1) if (!covered.has(`${r},${c}`)) row.append(cell(r, c));
    }
  };
  // drawIn draws at once the columns and rows that reach `wide` and `tall` pixels from the sheet's start, at most as
  // many as would at the sheet's own width and height (a hidden one is none wide).
  const drawIn = (wide, tall) => {
    const more = (drawn, count, far, size, most) => count < most && drawn < far && count < Math.ceil(far / Math.max(size, 8));
    for (;;) {
      if (more(tableWidth, columnCount, wide, columnPx, SHEET_COLUMNS)) addColumns(columnCount + 1);
      else if (more(tableHeight, rowCount, tall, rowPx, SHEET_ROWS)) addRows(rowCount + 1);
      else return;
    }
  };
  // Past what is in view a sheet is drawn as far as a view's worth more each way and a hundred rows and eight
  // columns past that, again each time it is scrolled beyond them: a few columns and rows at a time, each turn after
  // a frame is shown, so a sheet comes up in one short frame and a press never waits behind a long one. A sheet no
  // longer shown (another sheet, or another file in its place) stops being drawn.
  let aheadColumns = 0;
  let aheadRows = 0;
  let later = false;
  let stopped = false;
  const drawAhead = (slice = SLICE_MS) => {
    const until = performance.now() + slice;
    while ((columnCount < aheadColumns || rowCount < aheadRows) && performance.now() < until) {
      if (columnCount < aheadColumns) addColumns(columnCount + 1);
      else addRows(rowCount + 1);
    }
    return columnCount >= aheadColumns && rowCount >= aheadRows;
  };
  const drawLater = () => {
    if (later || stopped) return;
    later = true;
    afterFrame().then(() => {
      later = false;
      if (!stopped && table.isConnected && !drawAhead()) drawLater();
    });
  };
  // What is in view is drawn at once, and what scrolling brings near as far as half a view past it.
  const fill = (views = 1) => {
    const [left, top, width, height] = [grid.scrollLeft, grid.scrollTop, grid.clientWidth, grid.clientHeight];
    drawIn((left + width * views) / zoom, (top + height * views) / zoom);
    const wantColumns = Math.ceil((left + width * 2) / zoom / Math.max(columnPx, 8));
    const wantRows = Math.ceil((top + height * 2) / zoom / Math.max(rowPx, 8));
    if (wantColumns > Math.max(aheadColumns, columnCount)) aheadColumns = Math.min(SHEET_COLUMNS, wantColumns + 8);
    if (wantRows > Math.max(aheadRows, rowCount)) aheadRows = Math.min(SHEET_ROWS, wantRows + 100);
    if (columnCount < aheadColumns || rowCount < aheadRows) drawLater();
  };
  const onScroll = () => fill(1.5);
  const onResize = () => fill();
  grid.replaceChildren(table);
  fill();

  let chosen = null;
  const lit = [];
  // The cells of a range chosen whole (a named range gone to), lit until another cell is chosen.
  const ranged = [];
  const choosePlace = (r, c) => {
    const key = covered.get(`${r},${c}`) ?? `${r},${c}`;
    const td = cells.get(key);
    if (!td) return;
    ranged.splice(0).forEach((cell) => cell.classList.remove("in-range"));
    chosen?.classList.remove("chosen");
    lit.splice(0).forEach((th) => th.classList.remove("lit"));
    chosen = td;
    td.classList.add("chosen");
    const [top, left] = key.split(",").map(Number);
    for (let i = 0; i < td.colSpan; i += 1) lit.push(head.cells[left + 1 + i]);
    for (let i = 0; i < td.rowSpan; i += 1) lit.push(body.rows[top + i]?.cells[0]);
    lit.forEach((th) => th?.classList.add("lit"));
    const value = data[top]?.[left];
    choose({ r: top, c: left, formula: value?.f ? `=${value.f}` : null, text: td.textContent });
    td.scrollIntoView({ block: "nearest", inline: "nearest" });
  };
  const onClick = (event) => {
    const td = event.target.closest?.("td");
    if (td && grid.contains(td)) choosePlace(Number(td.dataset.r), Number(td.dataset.c));
  };
  const moves = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] };
  // An arrow moves one cell; with ⌘ (Ctrl) it goes to the used cells' edge that way, or the sheet's first row or column.
  const onKey = (event) => {
    const move = moves[event.key];
    if (!move || !chosen) return;
    event.preventDefault();
    const far = event.metaKey || event.ctrlKey;
    const step = (at, by, span, last) => (far ? (by < 0 ? 0 : Math.max(at, last)) : at + (by > 0 ? span : by));
    const r = move[0] ? step(Number(chosen.dataset.r), move[0], chosen.rowSpan, allRows - 1) : Number(chosen.dataset.r);
    const c = move[1] ? step(Number(chosen.dataset.c), move[1], chosen.colSpan, allColumns - 1) : Number(chosen.dataset.c);
    if (r < 0 || c < 0 || r >= SHEET_ROWS || c >= SHEET_COLUMNS) return;
    if (r >= rowCount || c >= columnCount) {
      addRows(Math.min(SHEET_ROWS, Math.max(rowCount, r + 1)));
      addColumns(Math.min(SHEET_COLUMNS, Math.max(columnCount, c + 1)));
    }
    choosePlace(r, c);
  };
  // The cells whose words hold the ones looked for, whatever their letters' case, a row after another: where each is
  // and what it says. A hidden row's or column's aren't among them, nor one under a merged cell.
  const find = (wanted) => {
    const words = wanted.toLowerCase();
    const found = [];
    if (words) data.forEach((row, r) => {
      if (!row || ws["!rows"]?.[r]?.hidden) return;
      row.forEach((value, c) => {
        if (!value || value.t === "z" || covered.has(`${r},${c}`) || ws["!cols"]?.[c]?.hidden) return;
        const text = value.w ?? (value.v == null ? "" : String(value.v));
        if (text.toLowerCase().includes(words)) found.push({ r, c, text });
      });
    });
    return found;
  };
  const drawnCell = (r, c) => cells.get(`${r},${c}`) ?? null;
  const chooseRange = (r, c, to) => {
    choosePlace(r, c);
    for (let row = r; to && row <= to.r; row += 1) for (let column = c; column <= to.c; column += 1) {
      const cell = cells.get(`${row},${column}`);
      if (cell) ranged.push(cell);
    }
    ranged.forEach((cell) => cell.classList.add("in-range"));
    return chosen;
  };
  // A cell to be shown is drawn with a view's worth past it, so that it can be scrolled to wherever in the view.
  const reach = (r, c) => {
    addRows(Math.min(SHEET_ROWS, r + 1 + Math.ceil(grid.clientHeight / zoom / Math.max(rowPx, 8))));
    addColumns(Math.min(SHEET_COLUMNS, c + 1 + Math.ceil(grid.clientWidth / zoom / Math.max(columnPx, 8))));
    return drawnCell(r, c);
  };
  const resize = new ResizeObserver(onResize);
  resize.observe(grid);
  grid.addEventListener("scroll", onScroll);
  grid.addEventListener("click", onClick);
  grid.addEventListener("keydown", onKey);
  return {
    zoom(value) { zoom = value; table.style.zoom = String(value); fill(); },
    chosen: () => (chosen ? { r: Number(chosen.dataset.r), c: Number(chosen.dataset.c) } : null),
    choose: chooseRange,
    find,
    holds: () => data.some((row) => row?.some((value) => value && value.t !== "z")),
    cell: drawnCell,
    reach,
    // Every row and column the sheet uses drawn, as printing it on paper wants: in long turns, few frames between, as it is waited for.
    async drawUsed() {
      for (aheadRows = Math.max(aheadRows, allRows), aheadColumns = Math.max(aheadColumns, allColumns); !stopped && !drawAhead(SLICE_MS * 40);) await afterFrame();
    },
    stop() {
      stopped = true;
      resize.disconnect();
      grid.removeEventListener("scroll", onScroll);
      grid.removeEventListener("click", onClick);
      grid.removeEventListener("keydown", onKey);
    },
  };
}
