// From the light view, which shows a file while the editor loads, to the
// editor with the file open in it: what the person was reading stays in view
// (the paragraph, the sheet and its cells, the slide), and a key or press
// under way isn't split between the two.

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const frame = () => new Promise((resolve) => requestAnimationFrame(() => resolve()));
// The person rests this long, with nothing held down, before the editor takes the light view's place.
const QUIET_MS = 500;
const squeezed = (text) => String(text ?? "").replace(/\s+/gu, "");

/**
 * Watches what the person does in the light view. `rest` waits until they
 * pause: no key or pointer held, no input or scrolling for a moment, and no
 * text of the view chosen, which the editor's coming would drop before it is
 * copied. `last` is when they last did something.
 */
export function watchReading(light) {
  const keys = new Set();
  let pointers = 0, last = 0, copied = "";
  const stop = new AbortController();
  const on = (target, type, handler) => target.addEventListener(type, (event) => { if (event.isTrusted) handler(event); },
    { capture: true, passive: true, signal: stop.signal });
  const moved = () => { last = performance.now(); };
  on(window, "keydown", (event) => { keys.add(event.code); moved(); });
  on(window, "keyup", (event) => { keys.delete(event.code); moved(); });
  on(window, "pointerdown", () => { pointers += 1; moved(); });
  for (const type of ["pointerup", "pointercancel"]) on(window, type, () => { pointers = Math.max(0, pointers - 1); moved(); });
  on(window, "wheel", moved);
  on(window, "touchmove", moved);
  on(light, "scroll", moved);
  on(document, "copy", () => { copied = String(getSelection()); });
  // Let go outside the frame, which hears no more of it.
  on(window, "blur", () => { keys.clear(); pointers = 0; });
  const chosen = () => {
    const selection = getSelection();
    return Boolean(selection && !selection.isCollapsed && light.contains(selection.anchorNode) && String(selection) !== copied);
  };
  return {
    async rest() {
      while (keys.size || pointers || chosen() || performance.now() - last < QUIET_MS) await sleep(100);
    },
    last: () => last,
    stop: () => stop.abort(),
  };
}

/**
 * Whether the light view found nothing to read, as in a new document, or
 * couldn't read the file: it would only look like an editor that takes no keys.
 * A sheet says whether any of its cells has words, the ones not drawn yet too.
 */
export function blank(ext, page, tabs) {
  if (ext === "docx") {
    return ![...page.querySelectorAll("section.docx")].some((section) => section.textContent.trim() || section.querySelector("img, table, svg"));
  }
  if (ext === "xlsx") {
    return Boolean(page.querySelector(".grid.unreadable"))
      || tabs.querySelectorAll('[role="tab"]').length <= 1 && !(page.sheetRead?.holds?.() ?? page.querySelector(".grid td > span"));
  }
  return !page.textContent.trim() && !page.querySelector("img, svg, video, canvas, table");
}

/** Where the person reads in the light view: what the editor shows in its place. */
export function readPlace(ext, light, tabs) {
  if (ext === "docx") return documentPlace(light);
  if (ext === "xlsx") return sheetPlace(light, tabs);
  const top = light.getBoundingClientRect().top;
  // The first slide more than half in view.
  const slide = [...light.querySelectorAll("[data-slide-index]")].find((element) => {
    const box = element.getBoundingClientRect();
    return box.bottom - box.height / 2 > top;
  });
  return { slide: Number(slide?.dataset.slideIndex ?? 0) };
}

// The first of the body's paragraphs in view, by its words (the light view's
// pages needn't end where the editor's do), those it goes on with on the next
// page among them; how far through the document, for a place where none reads alike.
function documentPlace(light) {
  if (light.scrollTop < 8) return null;
  const top = light.getBoundingClientRect().top;
  const paragraphs = [];
  for (const p of light.querySelectorAll("section.docx article p")) {
    if (p.closest("table")) continue;
    const text = squeezed(p.textContent), last = paragraphs.at(-1);
    if (p.dataset.continued && last) Object.assign(last, { text: last.text + text, end: p });
    else if (text) paragraphs.push({ text, end: p });
  }
  const fraction = light.scrollTop / Math.max(1, light.scrollHeight);
  const at = paragraphs.findIndex(({ end }) => end.getBoundingClientRect().bottom > top + 1);
  if (at < 0) return { fraction };
  const { text } = paragraphs[at];
  return { fraction, text, nth: paragraphs.slice(0, at).filter((one) => one.text === text).length };
}

// The sheet shown, the cell at its view's top left, the rows and columns in
// view and the chosen cell.
function sheetPlace(light, tabs) {
  const grid = light.querySelector(".grid");
  const corner = grid?.querySelector("thead th")?.getBoundingClientRect();
  if (!corner) return null;
  const view = grid.getBoundingClientRect();
  const span = (boxes, start, end) => {
    const first = boxes.findIndex((box) => box[end] > corner[end] + 1);
    const count = boxes.slice(first).filter((box) => box[start] < view[end] - 1).length;
    return { first: Math.max(0, first), count };
  };
  const rows = span([...grid.querySelectorAll("tbody tr")].map((row) => row.getBoundingClientRect()), "top", "bottom");
  const columns = span([...grid.querySelectorAll("thead th")].slice(1).map((head) => head.getBoundingClientRect()), "left", "right");
  const chosen = grid.querySelector("td.chosen");
  return { sheet: tabs.querySelector('[role="tab"][aria-selected="true"]')?.textContent ?? null, rows, columns,
    chosen: chosen ? { row: Number(chosen.dataset.r), column: Number(chosen.dataset.c) } : null };
}

/** Shows the place in the editor, the file open in it; its caret goes there too. */
export async function showPlace(ext, control, place) {
  if (!place) return;
  if (ext === "docx") return showParagraph(control, place);
  if (ext === "xlsx") return showCells(control, place);
  await control.execute("slide.go", { index: place.slide });
}

// The editor scrolls only as far as shows the caret, so from the document's
// end back to the paragraph it comes near the view's top.
async function showParagraph(control, place) {
  const { blocks = [] } = await control.docInspect();
  const paragraphs = blocks.filter((block) => block.type === "paragraph");
  const alike = paragraphs.filter((block) => squeezed(block.text) === place.text);
  const block = alike[Math.min(place.nth, alike.length - 1)]
    ?? paragraphs[Math.min(paragraphs.length - 1, Math.floor(place.fraction * paragraphs.length))];
  if (!block) return;
  for (const { index } of [paragraphs.at(-1), block]) {
    await control.execute("caret.set", { pos: { off: 0, path: [index], story: "body" } });
    await rested(control);
  }
}

// Waits until the editor's caret stays put: it eases a scroll over about a
// quarter of a second, which may not have begun at the first look.
async function rested(control) {
  await sleep(120);
  let { caret } = await control.uiInspect(), still = 0;
  for (let tries = 0; tries < 30 && still < 3; tries += 1) {
    await sleep(70);
    const next = (await control.uiInspect()).caret;
    still = next && caret && Math.abs(next.y - caret.y) < 0.5 ? still + 1 : 0;
    caret = next;
  }
}

const columnName = (column) => (column >= 26 ? columnName(Math.floor(column / 26) - 1) : "") + String.fromCharCode(65 + (column % 26));
const cellName = (row, column) => `${columnName(column)}${row + 1}`;

async function showCells(control, { sheet, rows, columns, chosen }) {
  if (sheet) await control.execute("sheet.activate", { sheet });
  const choose = async (row, column) => {
    const cell = cellName(row, column);
    await control.execute("selection.set", { range: cell, active: cell });
    await frame();
  };
  // The editor scrolls only as far as shows a chosen cell: chosen from far
  // past it, the view's first cell comes to its top left.
  await choose(Math.min(1_048_575, rows.first + 400), Math.min(16_383, columns.first + 60));
  const far = (await control.uiInspect()).scroll ?? [0, 0];
  await choose(rows.first, columns.first);
  // A cell in frozen rows or columns is shown without scrolling the panes
  // past them, which stay far away (and the wheel seems dead): the first
  // cell past the frozen ones, chosen, brings them back, and the view's
  // first cell is chosen again.
  let scroll = (await control.uiInspect()).scroll ?? [0, 0];
  if (scroll[1] === far[1] && far[1] > 0) {
    for (let row = rows.first + 1; row < rows.first + 100 && scroll[1] === far[1]; row += 1) {
      await choose(row, columns.first);
      scroll = (await control.uiInspect()).scroll ?? scroll;
    }
  }
  if (scroll[0] === far[0] && far[0] > 0) {
    for (let column = columns.first + 1; column < columns.first + 100 && scroll[0] === far[0]; column += 1) {
      await choose(rows.first, column);
      scroll = (await control.uiInspect()).scroll ?? scroll;
    }
  }
  await choose(rows.first, columns.first);
  const within = (at, span) => at >= span.first && at < span.first + Math.max(1, span.count - 1);
  if (chosen && within(chosen.row, rows) && within(chosen.column, columns)) await choose(chosen.row, chosen.column);
}
