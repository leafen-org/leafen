// The grid of a sheet in the light view (light-sheet.js): its cells from A1, drawn as the view comes to them, the
// chosen one, and what a page asks of the sheet shown. A row the view passed has its height and its number; its cells
// are drawn once the view is near it: with every row's drawn, a sheet scrolled far down and then across had a cell for
// each of its rows in each of its columns, hundreds of thousands of them.
import { showUnreadable } from "./light-sheet-book.js";
import { cellDrawer, wordsOf } from "./light-sheet-cell.js";
import { cellsCopied } from "./light-sheet-copied.js";
import { hiddenRowsOf, shownRows } from "./light-sheet-hidden.js";
import { sheetRange } from "./light-sheet-range.js";
import { lettersOf, rowsByWords } from "./light-sheet-rows.js";
import { sheetStays } from "./light-sheet-stays.js";
import { wordsIn } from "./light-sheet-tools.js";
import { unreadRows } from "./light-sheet-unread.js";

// A sheet reaches as far as Excel's, every row drawn; its rows and columns are drawn
// as the grid's view comes to them.
const SHEET_ROWS = 1048576;
const SHEET_COLUMNS = 16384;

// Where a sheet drawn as a drive's preview does ends before its cells do (light-sheet.js), and the grid's own numbers
// and letters: a page's embed's, and the office's sheets' and the drive's preview's (google).
const USED_ROWS = 20;
const USED_COLUMNS = 6;
const NUMBERS_PX = 50;
const LETTERS_PX = 22;
const GOOGLE_NUMBERS_PX = 46;
const GOOGLE_LETTERS_PX = 24;
// How long a turn of drawing the rows and columns past the view takes at most, in milliseconds (sheetGrid's drawAhead).
const SLICE_MS = 6;
// A cell gone to more rows than this past those drawn has the rows between drawn before their words are read.
const FAR_ROWS = 200;
// A column's and a row's pixels, as Excel counts them (light-sheet.js).
const columnPixels = (width, digit) => Math.trunc((256 * width + Math.trunc(128 / digit)) / 256 * digit);
const rowPixels = (points) => Math.round(points * 4 / 3);

// afterFrame settles in a task of its own once the next frame is shown, or after a tenth of a second where none is
// (a page out of sight draws no frames).
export function afterFrame() {
  return new Promise((done) => {
    const late = setTimeout(done, 100);
    requestAnimationFrame(() => {
      clearTimeout(late);
      setTimeout(done);
    });
  });
}

// sheetGrid draws one sheet into grid from A1 at its sizes, its cells in their formats (looks, an Excel file's),
// adds empty rows and columns as the grid's view needs them, and keeps the chosen cell; it tells choose the chosen
// cell's place and what the formula bar says for it. Its rows are lines of the grid: each its own, or, where the page
// folds some, as `folded` says (light-sheet-folds.js). google, for the office and the drive, has the sheet drawn as
// theirs are: words taller than their cell show from their first line (wordsFromTop), and rows the file leaves
// unsized are as tall as theirs (light-sheet-rows.js); a page's embed has both its own way. The rows and columns the
// sheet hides are drawn as each of them draws them (light-sheet-hidden.js).
export function sheetGrid(XLSX, ws, say, grid, choose, sizes, looks, used = false, folded = null, google = false) {
  if (!ws) {
    showUnreadable(grid, say);
    return { zoom() {}, stop() {}, find: () => [], cell: () => null, reach: () => null, stays: { rows: 0, columns: 0 }, holds: () => false, drawUsed: async () => {}, chosen: () => null, range: () => null, copied: () => null, choose: () => null, corner: () => null };
  }
  grid.classList.remove("unreadable");
  // A sheet the file has from the right (light-sheet.js).
  const fromRight = grid.dir === "rtl";
  const range = ws["!ref"] ? XLSX.utils.decode_range(ws["!ref"]) : { e: { r: -1, c: -1 } };
  const allRows = range.e.r + 1;
  const allColumns = range.e.c + 1;
  // What stands over the cells (sizes.end, light-sheet-more.js) may end after them.
  const [endRows, endColumns] = [Math.max(allRows, (sizes.end?.r ?? -1) + 1), Math.max(allColumns, (sizes.end?.c ?? -1) + 1)];
  const sheetRows = used ? Math.max(endRows, USED_ROWS) : SHEET_ROWS;
  const hidden = hiddenRowsOf(ws, sheetRows);
  const lines = folded ? folded(allRows, ws) : shownRows(sheetRows, hidden, ws["!merges"] ?? []);
  const lastRows = lines.count;
  const lastColumns = used ? Math.max(endColumns, USED_COLUMNS) : SHEET_COLUMNS;
  const data = ws["!data"] ?? [];
  const covered = new Map();
  // A merged cell spans the lines of its rows, and covers its other cells.
  const spans = new Map();
  for (const merge of lines.merges) {
    spans.set(`${merge.s.r},${merge.s.c}`, [lines.lineOf(merge.e.r) - lines.lineOf(merge.s.r) + 1, merge.e.c - merge.s.c + 1]);
    for (let r = merge.s.r; r <= merge.e.r; r += 1) for (let c = merge.s.c; c <= merge.e.c; c += 1) {
      if (r !== merge.s.r || c !== merge.s.c) covered.set(`${r},${c}`, `${merge.s.r},${merge.s.c}`);
    }
  }
  const table = document.createElement("table");
  table.style.setProperty("--cell-over", "var(--grid-line)");
  const columns = document.createElement("colgroup");
  const numbersColumn = document.createElement("col");
  table.classList.toggle("google", google);
  const numbersPx = google ? GOOGLE_NUMBERS_PX : NUMBERS_PX;
  numbersColumn.style.width = `${numbersPx}px`;
  columns.append(numbersColumn);
  const head = table.createTHead().insertRow();
  head.append(document.createElement("th"));
  const body = table.createTBody();
  table.prepend(columns);
  const cells = new Map();
  // Each line drawn, and how many of its columns' cells it has; those that stand for rows folded.
  const rows = [];
  const filled = [];
  const folds = [];
  let rowCount = 0;
  let columnCount = 0;
  let shownColumns = 0;
  // The office marks the numbers and letters beside the rows and columns hidden (light-sheet-hidden.js).
  const marked = google && !used && !folded;
  // The table as wide as its columns, so each keeps its width whatever is in it; and as tall as its letters' row
  // and the rows drawn.
  let tableWidth = numbersPx;
  let tableHeight = google ? GOOGLE_LETTERS_PX : LETTERS_PX;
  const lettersPx = tableHeight;
  const lefts = [0];
  let zoom = 1;

  const columnPx = columnPixels(sizes.columnWidth, sizes.digit);
  const rowPx = rowPixels(sizes.rowPoints);
  // A cell's format, by the place its part names (markFormats), the first for one that names none; none for a
  // cell the sheet doesn't have.
  const ownLook = (r, c) => (looks && r >= 0 && c >= 0 && data[r]?.[c] ? looks.looks[data[r][c].xf ?? 0] ?? null : null);
  // With what the sheet's rules give the cell, which may have nothing in it (light-sheet-rules.js).
  const lookOf = sizes.ruled ? (r, c) => sizes.ruled(r, c, ownLook(r, c)) : ownLook;
  // The sheet's letters are those of its first format, which a cell's own stand over.
  const basePoints = looks?.base?.font.size ?? 11;
  if (looks?.base) Object.assign(table.style, looks.base.font.css);
  // A drive's preview sets a point of the file's letters as a pixel (light-sheet-rows.js). A file that names no letters has
  // the table's, asked for once: asked for each cell, it has the browser style the whole table drawn so far each time.
  let own = "";
  const letters = lettersOf(used, (look) => look?.font.css.fontFamily ?? looks?.base?.font.css.fontFamily ?? (own ||= getComputedStyle(table).fontFamily));
  const columnWidth = (c) => {
    const column = ws["!cols"]?.[c];
    if (column?.hidden) return 0;
    return column?.width == null ? columnPx : columnPixels(column.width, sizes.digit);
  };
  // A row the file gives no height of its own is as tall as its words need (light-sheet-rows.js), or the sheet's rows'
  // height where that is more.
  const byWords = rowsByWords({ grid, data, lookOf: ownLook, base: looks?.base ?? null, basePoints, spans, columnWidth, google, fixed: !google && sizes.rowsFixed, letters });
  const rowHeight = (r) => {
    const row = ws["!rows"]?.[r];
    return row?.hidden ? 0 : row?.hpt == null ? Math.max(rowPx, looks ? byWords.of(r) : 0) : rowPixels(row.hpt);
  };
  const fileHeight = (r) => {
    const row = ws["!rows"]?.[r];
    return row?.hidden ? 0 : row?.hpt == null ? rowPx : rowPixels(row.hpt);
  };
  // A cell with a formula holds something even where the file keeps no value of it.
  const empty = (r, c) => {
    const value = data[r]?.[c];
    return !covered.has(`${r},${c}`) && !spans.has(`${r},${c}`) && (!value || (value.t === "z" && !value.f));
  };
  // One of them, drawn (light-sheet-cell.js).
  const cell = cellDrawer({ data, spans, cells, lines, looks, lookOf, basePoints, rowHeight, columnWidth, empty, lastColumns, letters, byWords, fromRight, google, used, dress: sizes.dress });
  // What the file has stay in view as the sheet is scrolled, in the office's (light-sheet-stays.js).
  const held = google && !used && !folded ? sizes.stays : null;
  let heldLines = 0;
  // Rows folded are no row of the sheet's, and nothing stays where any are.
  while (held && heldLines < lastRows && lines.rowAt(heldLines) < held.rows) heldLines += 1;
  const stays = sheetStays({ grid, table, lines: heldLines, columns: Math.min(held?.columns ?? 0, lastColumns), numbersPx, lettersPx,
    row: (line) => rows[line], width: columnWidth, zoomOf: () => zoom });
  const addColumns = (count) => {
    for (; columnCount < count; columnCount += 1) {
      const c = columnCount;
      const column = document.createElement("col");
      column.style.width = `${columnWidth(c)}px`;
      columns.append(column);
      tableWidth += columnWidth(c);
      table.style.width = `${tableWidth}px`;
      const letter = document.createElement("th");
      // A hidden column has no letter; the drive's letters the columns shown one after another (light-sheet-hidden.js).
      if (columnWidth(c)) letter.textContent = XLSX.utils.encode_col(used && !folded ? shownColumns : c);
      if (columnWidth(c)) shownColumns += 1;
      if (marked && columnWidth(c)) {
        letter.classList.toggle("hides-before", c > 0 && !columnWidth(c - 1));
        letter.classList.toggle("hides-after", !columnWidth(c + 1));
      }
      stays.column(letter, c);
      head.append(letter);
    }
    for (const fold of folds) fold.colSpan = columnCount + 1;
  };
  // Rows drawn before their words are read (`unread`) stand at their file's heights till then (light-sheet-unread.js).
  const addRows = (count, unread = false) => {
    if (looks && !unread && count - rowCount > 1) byWords.ahead(Math.max(0, lines.rowAt(rowCount)), lines.rowAt(count - 1));
    if (unread) later.mark(rowCount, count);
    for (; rowCount < count; rowCount += 1) {
      const r = lines.rowAt(rowCount);
      // Not insertRow, which walks the rows there are for each one added: 21 s to the 45,000th.
      const row = body.appendChild(document.createElement("tr"));
      rows.push(row);
      filled.push(r < 0 ? Infinity : 0);
      const tall = r < 0 ? rowPx : unread ? fileHeight(r) : rowHeight(r);
      row.style.height = `${tall}px`;
      tableHeight += tall;
      if (r < 0) {
        folds.push(Object.assign(document.createElement("td"), { className: "folded", colSpan: columnCount + 1, textContent: lines.wordsAt(rowCount) }));
        row.append(folds.at(-1));
        continue;
      }
      const number = document.createElement("th");
      number.textContent = String((used && !folded ? rowCount : r) + 1);
      if (marked) {
        number.classList.toggle("hides-before", r > 0 && lines.lineOf(r - 1) < 0);
        number.classList.toggle("hides-after", r + 1 < sheetRows && lines.lineOf(r + 1) < 0);
      }
      stays.line(number, rowCount);
      row.append(number);
    }
  };
  const stand = (td, line, c) => {
    stays.column(td, c, td.colSpan);
    stays.line(td, line, td.rowSpan);
    stays.words(td, c);
    stays.merged(td, line, c);
    return td;
  };
  // A line's cells as far as the columns drawn; and those of a row above that one merged down to this stands in, whose
  // place the others are beside. A cell of the range chosen is lit as it comes.
  const fillLine = (line) => {
    const from = filled[line];
    if (from >= columnCount) return;
    if (later.has(line)) later.settle(line);
    filled[line] = columnCount;
    const r = lines.rowAt(line);
    for (let c = from; c < columnCount; c += 1) {
      const under = covered.get(`${r},${c}`);
      if (under !== undefined) {
        const above = lines.lineOf(Number(under.slice(0, under.indexOf(","))));
        if (above >= 0 && above < line) fillLine(above);
        continue;
      }
      const td = stand(cell(r, c), line, c);
      block.light(td, r, c);
      rows[line].append(td);
    }
  };
  const fillLines = (from, to) => {
    for (let line = Math.max(0, from); line <= Math.min(rowCount - 1, to); line += 1) fillLine(line);
  };
  // The line drawn at a height of the sheet, the last one past them all: by where each stands, not by the heights
  // asked for, as a row asked to be lower than its lines (none tall) stands as tall as them.
  const lineAt = (y) => {
    let [low, high] = [0, Math.max(0, rowCount - 1)];
    while (low < high) {
      const middle = (low + high + 1) >> 1;
      if (rows[middle].offsetTop <= y) low = middle;
      else high = middle - 1;
    }
    return low;
  };
  // The lines between two heights of the view, in views from its top.
  const linesNear = (above, below) => {
    const [top, tall] = [grid.scrollTop / zoom, grid.clientHeight / zoom];
    return [lineAt(top - tall * above), lineAt(top + tall * below)];
  };
  // drawIn draws at once the columns and rows that reach `wide` and `tall` pixels from the sheet's start, at most as
  // many as would at the sheet's own width and height (a hidden one is none wide).
  const drawIn = (wide, tall) => {
    const more = (drawn, count, far, size, most) => count < most && drawn < far && count < Math.ceil(far / Math.max(size, 8));
    for (;;) {
      if (more(tableWidth, columnCount, wide, columnPx, lastColumns)) addColumns(columnCount + 1);
      else if (more(tableHeight, rowCount, tall, rowPx, lastRows)) addRows(rowCount + 1);
      else return;
    }
  };
  // Past what is in view a sheet is drawn as far as a view's worth more each way and a hundred rows and eight
  // columns past that, again each time it is scrolled beyond them, the cells of the rows a view's worth each way with
  // them: a few at a time, each turn after a frame is shown, so a sheet comes up in one short frame and a press never
  // waits behind a long one. A sheet no longer shown (another sheet, or another file in its place) stops being drawn.
  let aheadColumns = 0;
  let aheadRows = 0;
  let planned = false;
  let stopped = false;
  const later = unreadRows({ grid, rows, rowAt: (line) => lines.rowAt(line), heightOf: rowHeight, read: (from, to) => byWords.ahead(from, to),
    lineAt, zoomOf: () => zoom, grow: (by) => (tableHeight += by), afterFrame, stopped: () => stopped });
  // A far line gone to: the rows before it but a view's worth are drawn at once and their words read later.
  const addRowsTo = (count, line) => {
    const view = Math.ceil(grid.clientHeight / zoom / Math.max(rowPx, 8));
    if (looks && !folded && line - view - rowCount > FAR_ROWS) addRows(line - view, true);
    addRows(count);
  };
  const drawAhead = (slice = SLICE_MS) => {
    const until = performance.now() + slice;
    later.near();
    while ((columnCount < aheadColumns || rowCount < aheadRows) && performance.now() < until) {
      if (columnCount < aheadColumns) addColumns(columnCount + 1);
      else addRows(rowCount + 1);
    }
    // Those that came into view with it are whole at once: no row is seen without its cells.
    fillLines(...linesNear(0, 1));
    if (columnCount < aheadColumns || rowCount < aheadRows) return false;
    const [from, to] = linesNear(1, 2);
    for (let line = from; line <= to && line < rowCount; line += 1) {
      if (filled[line] >= columnCount) continue;
      if (performance.now() >= until) return false;
      fillLine(line);
    }
    return true;
  };
  const drawLater = () => {
    if (planned || stopped) return;
    planned = true;
    afterFrame().then(() => {
      planned = false;
      if (!stopped && table.isConnected && !drawAhead()) drawLater();
    });
  };
  // What is in view is drawn at once, and what scrolling brings near as far as half a view past it.
  const fill = (views = 1) => {
    later.near();
    // From the right, a sheet is scrolled the other way: its scrollLeft counts down from 0.
    const [left, top, width, height] = [Math.abs(grid.scrollLeft), grid.scrollTop, grid.clientWidth, grid.clientHeight];
    drawIn((left + width * views) / zoom, (top + height * views) / zoom);
    fillLines(...linesNear(0, views));
    fillLines(0, stays.lines - 1);
    stays.place();
    const wantColumns = Math.ceil((left + width * 2) / zoom / Math.max(columnPx, 8));
    const wantRows = Math.ceil((top + height * 2) / zoom / Math.max(rowPx, 8));
    if (wantColumns > Math.max(aheadColumns, columnCount)) aheadColumns = Math.min(lastColumns, wantColumns + 8);
    if (wantRows > Math.max(aheadRows, rowCount)) aheadRows = Math.min(lastRows, wantRows + 100);
    drawLater();
  };
  const onScroll = () => fill(1.5);
  const onResize = () => fill();
  let chosen = null;
  const lit = [];
  // More than one, chosen at once.
  const block = sheetRange({ grid, merges: ws["!merges"] ?? [], cells, rows, letters: head, lineOf: lines.lineOf,
    choose: (r, c) => choosePlace(r, c, true), drags: google && !used });
  grid.replaceChildren(table);
  fill();

  const choosePlace = (r, c, still = false) => {
    const key = covered.get(`${r},${c}`) ?? `${r},${c}`;
    const [top, left] = key.split(",").map(Number);
    if (lines.lineOf(top) >= 0 && lines.lineOf(top) < rowCount) fillLine(lines.lineOf(top));
    let td = cells.get(key);
    // A hidden row's cell has nothing drawn: a page's embed chooses it all the same (light-sheet-hidden.js).
    if (!td && !google && !folded && top < sheetRows && lines.lineOf(top) < 0) {
      td = document.createElement("td");
      Object.assign(td.dataset, { r: String(top), c: String(left) });
    }
    if (!td) return;
    block.clear();
    chosen?.classList.remove("chosen");
    lit.splice(0).forEach((th) => th?.classList.remove("lit"));
    chosen = td;
    td.classList.add("chosen");
    for (let i = 0; i < td.colSpan; i += 1) lit.push(head.cells[left + 1 + i]);
    for (let i = 0; i < td.rowSpan; i += 1) lit.push(body.rows[lines.lineOf(top) + i]?.cells[0]);
    lit.forEach((th) => th?.classList.add("lit"));
    stays.place();
    const value = data[top]?.[left];
    choose({ r: top, c: left, formula: value?.f ? `=${value.f}` : null, text: td.firstChild ? td.textContent : wordsOf(value) });
    // The rows two views' worth round it are as tall as their words before it is scrolled to, so it stays where it comes.
    if (lines.lineOf(top) >= 0) later.around(lines.lineOf(top), 2 * Math.ceil(grid.clientHeight / zoom / Math.max(rowPx, 8)));
    if (!still) td.scrollIntoView({ block: "nearest", inline: "nearest" });
  };
  const chosenPlace = () => (chosen ? { r: Number(chosen.dataset.r), c: Number(chosen.dataset.c) } : null);
  const onPress = (event) => block.press(event, chosenPlace());
  // Cells are what the mouse chooses there, and no words: those picked before, by Select all, are let go of.
  const onMouse = (event) => block.pressed() && event.button === 0 && event.target.closest?.("td") && (event.preventDefault(), getSelection()?.removeAllRanges(), grid.focus({ preventScroll: true }));
  const onClick = (event) => {
    const td = event.target.closest?.("td");
    if (!td || !grid.contains(td)) return;
    if (!block.pressed()) choosePlace(Number(td.dataset.r), Number(td.dataset.c));
    // A cell part of which was out of view as it was pressed comes into it once the press is over.
    else if (!block.now()) chosen?.scrollIntoView({ block: "nearest", inline: "nearest" });
  };
  const moves = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, fromRight ? 1 : -1], ArrowRight: [0, fromRight ? -1 : 1] };
  // An arrow moves one cell; with ⌘ (Ctrl) it goes to the used cells' edge that way, or the sheet's first row or column.
  // The office's sheets go past a hidden row or column to the next one shown that way, or, gone to an edge, back to the
  // last one shown; a page's embed goes to it (light-sheet-hidden.js). The drive's preview moves the cell clicked by no
  // arrow, nor scrolls: its ← and → go to the files beside (the drive's preview window takes them first).
  const onKey = (event) => {
    const move = moves[event.key];
    if (!move || !chosen) return;
    event.preventDefault();
    if (used) return;
    const far = event.metaKey || event.ctrlKey;
    const [at, left] = [Number(chosen.dataset.r), Number(chosen.dataset.c)];
    const step = (from, by, span, last) => (far ? (by < 0 ? 0 : Math.max(from, last)) : from + (by > 0 ? span : by));
    // The rows a cell spans down: the lines it spans, and those hidden between them.
    const tall = lines.lineOf(at) < 0 ? 1 : lines.rowAt(lines.lineOf(at) + chosen.rowSpan - 1) - at + 1;
    let r = !move[0] ? at : folded ? lines.step(at, far ? move[0] * lastRows : move[0] > 0 ? chosen.rowSpan : -1) : step(at, move[0], tall, allRows - 1);
    let c = move[1] ? step(left, move[1], chosen.colSpan, allColumns - 1) : left;
    const hiddenRow = !folded && r >= 0 && r < sheetRows && lines.lineOf(r) < 0;
    if (google && hiddenRow) r = lines.step(r, far ? -move[0] : move[0]);
    while (google && move[1] && c >= 0 && c < lastColumns && !columnWidth(c)) c += far ? -move[1] : move[1];
    // A hidden row gone to is drawn up to the row after it.
    const line = lines.lineOf(!google && hiddenRow ? lines.step(r, 1) : r);
    if (line < 0 || c < 0 || line >= lastRows || c >= lastColumns) return;
    if (line >= rowCount || c >= columnCount) {
      addRowsTo(Math.min(lastRows, Math.max(rowCount, line + 1)), line);
      addColumns(Math.min(lastColumns, Math.max(columnCount, c + 1)));
    }
    choosePlace(r, c);
  };
  const drawnCell = (r, c) => cells.get(`${r},${c}`) ?? null;
  const chooseRange = (r, c, to) => {
    choosePlace(r, c);
    if (to) block.set({ r, c }, to);
    return chosen;
  };
  // A cell to be shown is drawn with a view's worth past it, so that it can be scrolled to wherever in the view.
  const reach = (r, c) => {
    // Both asked before a row is added: asked after, the grid would lay them all out once more.
    const [line, view, across] = [lines.lineOf(r), Math.ceil(grid.clientHeight / zoom / Math.max(rowPx, 8)), Math.ceil(grid.clientWidth / zoom / Math.max(columnPx, 8))];
    addRowsTo(Math.min(lastRows, line + 1 + view), line);
    addColumns(Math.min(lastColumns, c + 1 + across));
    if (line >= 0) fillLines(line - view, line + view);
    return drawnCell(r, c);
  };
  const resize = new ResizeObserver(onResize);
  resize.observe(grid);
  grid.addEventListener("scroll", onScroll);
  grid.addEventListener("pointerdown", onPress);
  grid.addEventListener("mousedown", onMouse);
  grid.addEventListener("click", onClick);
  grid.addEventListener("keydown", onKey);
  return {
    // The line over a cell is a whole pixel of the screen however small the sheet is shown: below 100% it takes more of
    // its row, which the cell's words leave it, so that a row is as tall as the file has it, its cells drawn or not.
    zoom(value) {
      zoom = value;
      table.style.zoom = String(value);
      grid.style.setProperty("--sheet-zoom", String(value));
      table.style.setProperty("--cell-over", `calc(var(--grid-line) / ${Math.min(1, value)})`);
      fill();
    },
    // How many rows and columns stay as the sheet is scrolled, for what stands over them (light-sheet-drawing.js).
    stays: { rows: heldLines ? held.rows : 0, columns: held?.columns ?? 0 },
    chosen: chosenPlace,
    // The cells chosen at once, where they are more than one; and those chosen as they are copied.
    range: () => block.now(),
    copied: () => (chosen ? cellsCopied({ data, merges: ws["!merges"] ?? [], filtered: (r) => Boolean(ws["!autofilter"]) && lines.lineOf(r) < 0 }, block.now() ?? { ...chosenPlace(), to: chosenPlace() }) : null),
    choose: chooseRange,
    find: (wanted) => wordsIn(ws, covered, wanted),
    holds: () => data.some((row) => row?.some((value) => value && value.t !== "z")),
    cell: drawnCell,
    reach,
    // Where a cell starts and how large it is, in the sheet's pixels from its first cell's corner; null for one in a row
    // far past those drawn. A hidden row's is where the next one shown starts, and none tall.
    corner(r, c) {
      while (lefts.length <= c + 1) lefts.push(lefts.at(-1) + columnWidth(lefts.length - 1));
      const line = lines.lineOf(r) < 0 ? lines.lineOf(lines.step(r, 1)) : lines.lineOf(r);
      if (line < 0 || line - rowCount > FAR_ROWS) return null;
      let y = line < rowCount ? rows[line].offsetTop - lettersPx : tableHeight - lettersPx;
      for (let at = rowCount; at < line; at += 1) y += rowHeight(lines.rowAt(at));
      return { x: lefts[c], y, wide: columnWidth(c), tall: lines.lineOf(r) < 0 ? 0 : rowHeight(r) };
    },
    // The rows drawn that `wanted` names, those that hold cells given their values since (light-sheet-formulas.js) or what
    // rules take now, drawn again: words beside them no longer run on over them.
    redraw(wanted) {
      for (let line = 0; line < rowCount; line += 1) {
        const r = lines.rowAt(line);
        if (r < 0 || !wanted(r)) continue;
        if (later.has(line)) {
          byWords.forget(r);
          continue;
        }
        tableHeight -= rowHeight(r);
        byWords.forget(r);
        tableHeight += rowHeight(r);
        body.rows[line].style.height = `${rowHeight(r)}px`;
        if (line < stays.lines) stays.place();
        for (let c = 0; c < filled[line]; c += 1) {
          const old = cells.get(`${r},${c}`);
          if (!old) continue;
          const td = stand(cell(r, c), line, c);
          old.replaceWith(td);
          block.again(old, td, r, c);
        }
      }
      stays.place();
      const was = block.now();
      if (chosen && !chosen.isConnected) choosePlace(Number(chosen.dataset.r), Number(chosen.dataset.c));
      if (was && !block.now()) block.set(was, was.to, was.from);
    },
    // Every row and column the sheet uses drawn, as printing it on paper wants: in long turns, few frames between, as it
    // is waited for; `atOnce` with none between, for what prints now.
    async drawUsed(atOnce = false) {
      const turn = atOnce ? Infinity : SLICE_MS * 40;
      table.dataset.columns = String(endColumns);
      // The lines of the rows it uses, those it hides none of them.
      const usedLines = Math.min(lastRows, endRows - (folded ? 0 : hidden.filter((r) => r < endRows).length));
      for (aheadRows = Math.max(aheadRows, usedLines), aheadColumns = Math.max(aheadColumns, endColumns); !stopped && !drawAhead(turn);) await afterFrame();
      for (let line = 0, from = performance.now(); line < Math.min(usedLines, rowCount) && !stopped; line += 1) {
        fillLine(line);
        if (performance.now() - from < turn) continue;
        await afterFrame();
        from = performance.now();
      }
    },
    stop() {
      stopped = true;
      stays.stop();
      resize.disconnect();
      grid.removeEventListener("scroll", onScroll);
      block.stop();
      grid.removeEventListener("pointerdown", onPress);
      grid.removeEventListener("mousedown", onMouse);
      grid.removeEventListener("click", onClick);
      grid.removeEventListener("keydown", onKey);
    },
  };
}
