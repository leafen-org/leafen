// A Hangul file's page drawn to read — by the office's one reading module, and in the window a page's file opens in
// (builtin-apps/hwp-viewer) — on a canvas, where the browser shapes each run of text as the studio does. rhwp's SVG
// sets each letter apart, which breaks scripts whose letters join, such as Devanagari, and in a drawing of its own,
// which a find finds no word across and a copy gives a letter to a line. So the page's words are laid over the canvas
// as rhwp lays the page out (its getPageTextLayout): each run in a box of its own over where it is drawn, unpainted, a
// line's runs one after another and the lines in order — to pick, copy and find, the drive's preview's ⌘F and the
// browser's alike.
import { keepPicksToWords } from "./pickedWords.js";

/** What the runs of a page's layout read; nothing where the layout can't be read. */
function readOf(layout) {
  let runs = [];
  try {
    runs = JSON.parse(layout).runs ?? [];
  } catch {
    return [];
  }
  const read = [];
  let last = null;
  for (const run of runs) {
    // What the page shows where the file keeps something else (a footnote's mark).
    const letters = run.displayText ?? run.text ?? "";
    if (!letters.trim()) continue;
    let before = "";
    if (last) {
      const { run: was, letters: said } = last;
      const below = Math.abs(run.y - was.y) > Math.min(run.h, was.h) / 2 || run.x < was.x;
      before = below ? "\n" : run.x > was.x + was.w + 0.5 && !/\s$/u.test(said) ? " " : "";
    }
    // Only what is drawn with: a run's place and its font, not where each of its letters stands.
    const { x, y, w, h, fontFamily, fontSize, bold, italic } = run;
    last = { letters, before, run: { x, y, w, h, fontFamily, fontSize, bold, italic } };
    read.push(last);
  }
  return read;
}

/** What a page of an open file reads: read ahead of its drawing, or with it; nothing where its words stay the SVG's. */
export function readPage(doc, at) {
  try {
    return doc.getPageTextLayout ? readOf(doc.getPageTextLayout(at)) : [];
  } catch {
    return [];
  }
}

/** A page's words as one text: what a page not drawn yet holds meanwhile, the same as its words once drawn. */
export const textOf = (read) => read.map(({ before, letters }) => before + letters).join("");

const measuring = document.createElement("canvas").getContext("2d");

/** The faces each of a drawing's fonts falls back to, as rhwp's SVG names them, by the font's own name. */
function facesOf(drawing) {
  const faces = new Map();
  for (const text of drawing.querySelectorAll("text[font-family]")) {
    const all = text.getAttribute("font-family") ?? "";
    const first = all.split(",")[0].trim().replace(/^['"]|['"]$/gu, "");
    if (first && !faces.has(first)) faces.set(first, all);
  }
  return faces;
}

/** Whether a letter of the SVG stands within one of the runs: its place along the line, and its foot (the SVG's y). */
const within = (read, x, y) =>
  read.some(({ run }) => x >= run.x - 0.5 && x <= run.x + run.w && y >= run.y && y <= run.y + run.h * 1.5);

/**
 * A page's words over its drawing, in the faces its SVG `drawing` names: each run as wide as the page draws it, at
 * any width the page is shown at. The SVG keeps only its letters no run holds (a footnote's mark in the text), and
 * no white space between its parts; null, and the SVG as it was, where it doesn't say its size.
 */
function wordsOver(read, drawing) {
  const size = drawing.viewBox?.baseVal;
  if (!read.length || !size?.width || !size.height) return null;
  const faces = facesOf(drawing);
  for (const text of drawing.querySelectorAll("text")) {
    const x = Number(text.getAttribute("x"));
    const y = Number(text.getAttribute("y"));
    if (!text.closest("[transform]") && within(read, x, y)) text.remove();
  }
  const loose = document.createTreeWalker(drawing, NodeFilter.SHOW_TEXT);
  const blank = [];
  for (let node = loose.nextNode(); node; node = loose.nextNode()) if (!node.parentElement?.closest("text") && !node.textContent?.trim()) blank.push(node);
  blank.forEach((node) => node.remove());
  const layer = document.createElement("div");
  layer.className = "hwp-said";
  for (const { letters, before, run } of read) {
    // What parts the runs as they read, unseen: a gap the run before ends with, a line's end a break, which a copy
    // keeps (the browser copies a box after another with nothing between).
    if (before === "\n") layer.append(before, document.createElement("br"));
    else if (before && layer.lastElementChild) layer.lastElementChild.append(before);
    const span = document.createElement("span");
    span.textContent = letters;
    const font = run.fontSize || run.h || 1;
    const face = (run.fontFamily && faces.get(run.fontFamily)) || (run.fontFamily ? `"${run.fontFamily.replace(/["\\]/gu, "")}", serif` : "serif");
    const look = `${run.italic ? "italic " : ""}${run.bold ? "bold " : ""}`;
    let wide = 1;
    if (measuring && run.w > 0) {
      measuring.font = `${look}${font}px ${face}`;
      const natural = measuring.measureText(letters).width;
      if (natural > 0) wide = run.w / natural;
    }
    Object.assign(span.style, {
      left: `${(run.x / size.width) * 100}%`,
      top: `${(run.y / size.height) * 100}%`,
      // Of the page's width, as the drawing's are: 100cqw is the page's.
      fontSize: `${(font / size.width) * 100}cqw`,
      fontFamily: face,
      fontWeight: run.bold ? "bold" : "",
      fontStyle: run.italic ? "italic" : "",
      transform: wide === 1 ? "" : `scaleX(${wide})`,
    });
    layer.append(span);
  }
  keepPicksToWords(layer);
  return layer;
}

/**
 * How the words over a page look — not at all —, said once for every page that reads them (the drive's preview too):
 * the SVG over them only where it links, its words now in the boxes under it.
 */
function unpaintedWords() {
  if (document.getElementById("leafen-hwp-words")) return;
  const style = document.createElement("style");
  style.id = "leafen-hwp-words";
  style.textContent = [
    ".hwp-words * { fill: transparent !important; stroke: transparent !important; } .hwp-words image { display: none; }",
    ".hwp-words { pointer-events: none; } .hwp-words :is(a, text) { pointer-events: auto; }",
    ".hwp-said { position: absolute; inset: 0; container-type: inline-size; overflow: clip; line-height: 1; }",
    ".hwp-said > span { position: absolute; z-index: 1; white-space: pre; color: transparent; transform-origin: 0 0; cursor: text; }",
  ].join("\n");
  document.head.append(style);
}

/**
 * Draws a page of an open file in its place, `page`: on a canvas, sharp at the width it is shown at (`widest` at most)
 * on a screen of any density, `words`, its SVG, over it for its links. The page is seen first, and its words, `read`
 * then, put over it once it is; what it held unseen (textOf) stays till then. A page no canvas draws is its SVG alone.
 */
export function drawPage(doc, at, page, words, read = () => readPage(doc, at), widest = 820) {
  const canvas = document.createElement("canvas");
  const scale = Math.max(1, window.devicePixelRatio || 1) * Math.max(1, Math.min(widest, page.clientWidth || widest) / 794);
  try {
    doc.renderPageToCanvas(at, canvas, scale);
  } catch {
    return page.replaceChildren(words);
  }
  unpaintedWords();
  // All as wide as the page's place, as the SVG alone was, the canvas keeping its proportion.
  canvas.style.cssText = "display: block; width: 100%; height: auto;";
  words.classList.add("hwp-words");
  words.setAttribute("style", "position: absolute; top: 0; left: 0; width: 100%; height: 100%;");
  page.style.position = "relative";
  const unseen = page.querySelector(":scope > [hidden]");
  page.replaceChildren(canvas, words, ...(unseen ? [unseen] : []));
  requestAnimationFrame(() => window.setTimeout(() => {
    const said = wordsOver(read(), words);
    unseen?.remove();
    if (said) words.before(said);
  }));
}
