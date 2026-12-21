// Where the person pressed in what a file is read in while its editor comes
// (the light view), taken to the editor once it has the file: the cell, the
// place in a paragraph, the place on a slide. What is typed next goes there,
// as it would have had the editor been there when it was pressed. Written
// where nobody pressed — in a workbook's first cell, over its heading — it
// changed what the person never chose, so a place that can't be found in the
// editor is told so (`false`), and the one who asked keeps the keys from the
// editor until it is pressed again. With nothing pressed the editor is where
// it opens, at its first cell or its document's start, which is right.

import { pressEnter } from "./cell-editing.js";

const frame = () => new Promise((resolve) => requestAnimationFrame(() => resolve()));
// U+FFFC stands in the editor's text for a picture, a note's mark, a comment's end.
const squeezed = (text) => String(text ?? "").replace(/[\s\uFFFC]+/gu, "");
const bytes = (text) => new TextEncoder().encode(text).length;
const paragraphsOf = "section.docx article p";

/**
 * Tells `press` each place pressed in the light view of a file of the kind
 * `ext`, whose sheets `tabs` lists, for showPressed: null where what was
 * pressed has none (a page's header, the ground beside a page, a sheet's
 * headings). `down` says whether a press is under way.
 */
export function watchPresses(ext, light, tabs, press) {
  const stop = new AbortController();
  let down = false;
  const on = (target, type, handler) => target.addEventListener(type, (event) => { if (event.isTrusted) handler(event); },
    { capture: true, passive: true, signal: stop.signal });
  // The bars it is scrolled by are none of what it shows.
  const onBar = ({ target, clientX, clientY }) => {
    const box = target.getBoundingClientRect();
    return clientX > box.left + target.clientLeft + target.clientWidth || clientY > box.top + target.clientTop + target.clientHeight;
  };
  on(light, "pointerdown", (event) => { down = event.button === 0 && !(event.target.matches?.(".light, .grid") && onBar(event)); });
  on(window, "pointerup", (event) => {
    if (!down) return;
    down = false;
    press(placeAt[ext](light, tabs, event));
  });
  on(window, "pointercancel", () => { down = false; });
  on(tabs, "click", (event) => { if (event.target.closest?.('[role="tab"]')) press({ sheet: event.target.closest('[role="tab"]').textContent }); });
  return { down: () => down, stop: () => stop.abort() };
}

const placeAt = {
  docx(light, _, { clientX, clientY, target }) {
    const page = target.closest?.("section.docx");
    if (!page || target.closest("header, footer")) return null;
    // Where the browser put its own as it was pressed, or from where to where words were picked: the page may have moved since.
    const { anchorNode, anchorOffset, focusNode, focusOffset, isCollapsed } = getSelection() ?? {};
    const picked = light.contains(anchorNode ?? null) && light.contains(focusNode ?? null);
    const ends = !picked ? [caretAt(clientX, clientY)] : [[anchorNode, anchorOffset], ...(isCollapsed ? [] : [[focusNode, focusOffset]])];
    let found = ends.map((end) => end && inParagraph(...end));
    // Beside or under what is written on the page, at the nearest of it, as the editor has it.
    if (found.length === 1 && !found[0]) found = [nearestIn(page, clientX, clientY)];
    return found.every(Boolean) ? { light, ends: found } : null;
  },
  xlsx(light, tabs, { target }) {
    if (!target.closest?.(".grid td")) return null;
    // The view chooses the cell at the click that the press ends in, before any key after it is heard; a press let go in
    // another cell ends in none, and has no place.
    const place = { cell: null, sheet: undefined };
    addEventListener("click", ({ target: on }) => {
      if (!on.closest?.(".grid td")) return;
      place.cell = light.sheetRead?.chosen?.() ?? null;
      place.sheet = tabs.querySelector('[role="tab"][aria-selected="true"]')?.textContent;
    }, { once: true });
    return place;
  },
  pptx(light, _, { clientX, clientY, target }) {
    const slide = target.closest?.("[data-slide-index]");
    const box = slide?.getBoundingClientRect();
    return box ? { slide: Number(slide.dataset.slideIndex), x: (clientX - box.left) / box.width, y: (clientY - box.top) / box.height } : null;
  },
};

function caretAt(x, y) {
  const at = document.caretPositionFromPoint?.(x, y);
  if (at) return [at.offsetNode, at.offset];
  const range = document.caretRangeFromPoint?.(x, y);
  return range ? [range.startContainer, range.startOffset] : null;
}

/** The end of the paragraph of a page nearest to a place on it, or its start where that is over it. */
function nearestIn(page, x, y) {
  let nearest = null, least = Infinity;
  for (const paragraph of page.querySelectorAll(":scope article p")) {
    const box = paragraph.getBoundingClientRect();
    const away = Math.hypot(Math.max(box.left - x, 0, x - box.right), 10 * Math.max(box.top - y, 0, y - box.bottom));
    if (away < least) [nearest, least] = [paragraph, away];
  }
  return nearest && inParagraph(nearest, y < nearest.getBoundingClientRect().top ? 0 : nearest.childNodes.length);
}

/** A place in the page: its paragraph, how many letters of it are before it, and how many spaces after the last of them. */
function inParagraph(node, offset) {
  const paragraph = (node instanceof Element ? node : node.parentElement)?.closest(paragraphsOf);
  if (!paragraph) return null;
  const range = document.createRange();
  range.setStart(paragraph, 0);
  range.setEnd(node, offset);
  const before = range.toString();
  return { paragraph, letters: squeezed(before).length, spaces: before.length - before.trimEnd().length };
}

/**
 * Shows the place pressed in the editor, the file open in it, chosen as a
 * press there would have it: its cell, the caret in its paragraph. Answers
 * whether it is there.
 */
export async function showPressed(ext, control, canvas, place) {
  return showIn[ext](control, canvas, place).catch(() => false);
}

/** Presses the editor's canvas at a place in it, as a mouse does. */
export async function pressCanvas(canvas, x, y) {
  const on = canvas.getBoundingClientRect();
  const at = { bubbles: true, cancelable: true, composed: true, pointerId: 1, pointerType: "mouse", isPrimary: true, clientX: on.left + x, clientY: on.top + y };
  for (const [type, held] of [["pointermove", { button: -1 }], ["pointerdown", { button: 0, buttons: 1 }], ["pointerup", { button: 0 }]]) {
    canvas.dispatchEvent(new PointerEvent(type, { ...at, ...held }));
    // The engine takes each at its next frame.
    await frame();
  }
}

/**
 * Keeps what would be written from the editor until its canvas is pressed,
 * telling each time (`told`): where in the file it goes isn't known.
 */
export function keysWaitForPress(canvas, told) {
  const stop = new AbortController(), at = { capture: true, signal: stop.signal };
  const held = (event) => {
    const { key = "", ctrlKey, metaKey, isTrusted } = event;
    if (!isTrusted || ctrlKey || metaKey || event.type === "keydown" && key.length > 1 && !["Enter", "Backspace", "Delete"].includes(key)) return;
    event.stopImmediatePropagation();
    event.preventDefault();
    told();
  };
  // With the keyboard in none of its boxes no input method writes in one.
  document.activeElement?.blur();
  for (const type of ["keydown", "paste"]) addEventListener(type, held, at);
  addEventListener("pointerdown", ({ target }) => { if (target === canvas) stop.abort(); }, at);
}

const columnName = (column) => (column >= 26 ? columnName(Math.floor(column / 26) - 1) : "") + String.fromCharCode(65 + (column % 26));
const showIn = {
  async docx(control, _, { light, ends }) {
    const { blocks = [] } = await control.docInspect();
    const written = blocks.flatMap((block) => (block.type === "paragraph" ? [{ path: [block.index], text: block.text }]
      : (block.cells ?? []).flatMap((row, r) => row.flatMap((cell, c) => String(cell).split("\n").map((text, p) => ({ path: [block.index, r, c, p], text }))))));
    const places = [];
    for (const end of ends) {
      const found = alike(written, light, end);
      if (!found) return false;
      const { paragraph } = await control.execute("document.paragraph", { path: found.path });
      if (squeezed(paragraph?.text) !== squeezed(found.text)) return false;
      places.push({ story: "body", path: found.path, off: offsetIn(paragraph.text ?? "", found) });
    }
    if (places.length > 1) await control.execute("select.range", { anchor: places[0], focus: places[1] });
    else await control.execute("caret.set", { pos: places[0] });
    return true;
  },
  async xlsx(control, canvas, { sheet, cell }) {
    if (cell === null) return false;
    // A cell being written in is entered as another is pressed.
    if ((await control.uiInspect()).editor) {
      pressEnter(canvas);
      for (let tries = 0; tries < 20 && (await control.uiInspect()).editor; tries += 1) await frame();
      if ((await control.uiInspect()).editor) return false;
    }
    if (sheet) await control.execute("sheet.activate", { sheet });
    if (cell) await control.execute("selection.set", { range: `${columnName(cell.c)}${cell.r + 1}` });
    return true;
  },
  async pptx(control, canvas, { slide, x, y }) {
    await control.execute("slide.go", { index: slide });
    await frame();
    const { slideRect } = await control.uiInspect();
    if (!slideRect) return false;
    const [left, top, width, height] = slideRect;
    await pressCanvas(canvas, left + x * width, top + y * height);
    // It says what was chosen once it has drawn it.
    await control.uiInspect();
    await frame();
    return true;
  },
};

/**
 * The paragraph of the editor's that reads as the one pressed, and how many
 * letters of it are before the place: of several that read alike the one as
 * far down, where the page and the editor have as many.
 */
function alike(written, light, { paragraph, letters, spaces }) {
  const read = [];
  for (const p of light.querySelectorAll(paragraphsOf)) {
    const text = squeezed(p.textContent), last = read.at(-1);
    // One that goes on on the next page is one with what came before it.
    if (p.dataset.continued && last) {
      last.parts.push({ p, before: last.text.length });
      last.text += text;
    } else read.push({ text, parts: [{ p, before: 0 }] });
  }
  const at = read.findIndex(({ parts }) => parts.some(({ p }) => p === paragraph));
  if (at < 0) return null;
  const { text, parts } = read[at];
  const same = written.filter((one) => squeezed(one.text) === text);
  const asMany = read.filter((one) => one.text === text).length === same.length;
  const found = same.length === 1 ? same[0] : asMany ? same[read.slice(0, at).filter((one) => one.text === text).length] : null;
  return found && { ...found, letters: parts.find(({ p }) => p === paragraph).before + letters, spaces };
}

/** Where in a paragraph's text, in the bytes the editor counts by, a place is. */
function offsetIn(text, { letters, spaces }) {
  let at = 0;
  for (let left = letters; left > 0 && at < text.length; at += 1) if (squeezed(text[at])) left -= 1;
  for (let left = spaces; left > 0 && /\s/u.test(text[at] ?? ""); at += 1) left -= 1;
  return bytes(text.slice(0, at));
}
