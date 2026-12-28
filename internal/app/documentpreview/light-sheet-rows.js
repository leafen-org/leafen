// How tall a row the file gives no height of its own stands in the light view of a sheet (light-sheet-grid.js): as its
// words need, found before its cells are drawn, so a row once drawn keeps its height and what is seen never moves.
// Words on more lines than one — wrapped in their cell, or broken where they say so — step down by whole pixels (1.2
// of their letters, rounded), with room round them: the office's sheets 1px, a page's embed 4px; one line of words
// keeps 1.2 of its letters and the 2px under them. An embed grows no row of a sheet whose rows' height the file says
// was set (its sheetFormatPr's customHeight: `fixed`); the office's sheets grow them. The office's wrap words 7px
// narrower than their column — 3px inside each side and the line at its start —, where an embed wraps them as wide as
// the cell leaves them; the office's grow a row for a cell merged across it, an embed for no merged cell. Rows are
// read a hundred at a time from the first not yet read: one layout of all their words, set out at their cells' widths
// where nothing is seen.

import { keepWords } from "./light-words.js";

const ROWS_READ = 100;

/** WRAP_INSIDE is how much narrower than its cell's room the office's sheets wrap a cell's words, as a margin at their
   end. */
export const WRAP_INSIDE = "calc(3px - var(--grid-line))";

/** linePitch is how far down a cell's lines of words step, in whole pixels, for letters of `points`. */
export const linePitch = (points) => Math.round(points * 4 / 3 * 1.2);

// A drive's preview of a sheet (the root's data-extent="used") sets letters its own way: a point of the file's as a
// pixel, and its lines as far apart as their face has them (its own line height, a fraction of a pixel kept), a row of
// them as tall as they are and 1px more.
const faces = new Map();
/** faceLine is how far apart a face sets its lines, as a part of its size. */
export function faceLine(family) {
  if (!faces.has(family)) {
    const probe = Object.assign(document.createElement("div"), { textContent: "Hg" });
    // Large, so the whole pixels its parts are laid out in leave the part as fine as the face has it (Arial's 1.1499).
    probe.style.cssText = "position: absolute; inset-block-start: 0; visibility: hidden; font-size: 10000px; line-height: normal; white-space: pre;";
    probe.style.fontFamily = family;
    document.body.append(probe);
    const line = probe.getBoundingClientRect().height / 10000;
    probe.remove();
    if (!line) return 1.2;
    faces.set(family, line);
  }
  return faces.get(family);
}

/** lettersOf is how a sheet's letters stand: in pixels for its points, its lines' step, and one line's row. */
export function lettersOf(used, familyOf) {
  if (!used) return { px: (points) => (points * 4) / 3, pitch: (points) => linePitch(points), row: (points) => Math.round((points * 4) / 3 * 1.2 + 2), unit: "pt", below: 2 };
  return { px: (points) => points, pitch: (points, look) => points * faceLine(familyOf(look)), row: (points, look) => Math.round(points * faceLine(familyOf(look))) + 1, unit: "px", below: 1 };
}

/**
 * rowsByWords answers how tall each row's words need it (`of`), 0 for a row with none; reads at once the rows a
 * view is about to add (`ahead`), so a far cell gone to costs one layout; and reads a row again (`forget`) once its
 * words have changed. Words a canvas finds a line's width short of their room are one line without a layout.
 */
export function rowsByWords({ grid, data, lookOf, base, basePoints, spans, columnWidth, google, fixed, letters }) {
  const needs = new Map();
  let pen = null;
  let penFont = "";
  const fonts = new Map();
  const oneLine = (words, look, points, room) => {
    pen ??= document.createElement("canvas").getContext("2d");
    const key = `${points} ${look === base ? "" : look.font.css.fontFamily ?? ""} ${look.font.css.fontWeight ?? ""} ${look.font.css.fontStyle ?? ""}`;
    if (!fonts.has(key)) {
      const css = { ...base?.font.css, ...(look !== base ? look.font.css : null) };
      fonts.set(key, `${css.fontStyle ?? "normal"} ${css.fontWeight ?? "400"} ${points}${letters.unit} ${css.fontFamily ?? "Calibri, sans-serif"}`);
    }
    // A canvas parses the face it is given each time it is set, so it is set only when another is wanted.
    if (penFont !== fonts.get(key)) pen.font = penFont = fonts.get(key);
    return pen.measureText(words).width <= room - 1;
  };
  const roomOf = (r, c, look) => {
    let wide = -4 - look.indent * 9;
    for (let i = 0; i < (spans.get(`${r},${c}`)?.[1] ?? 1); i += 1) wide += columnWidth(c + i);
    return wide - (google ? 3 : 1);
  };
  const sizeOf = (look) => (look.font.size ?? basePoints) * (look.font.shift ? 0.7 : 1);
  /** Has a wrapped cell's words end its lines as the office's editor does, in the cell and as it is measured (light-words.js). */
  const keep = (words, r, c, look) => {
    const room = roomOf(r, c, look);
    return keepWords(words, (word) => oneLine(word, look, sizeOf(look), room));
  };
  const read = (from, to = from + ROWS_READ) => {
    const sizer = document.createElement("div");
    sizer.style.cssText = "position: absolute; inset-block-start: 0; inset-inline-start: 0; block-size: 0; overflow: hidden;"
      + ` visibility: hidden; contain: layout style; font-family: Calibri, sans-serif; font-size: 11${letters.unit}`;
    if (base) Object.assign(sizer.style, base.font.css);
    const asked = [];
    for (let r = from; r < Math.min(data.length, to); r += 1) {
      if (needs.has(r)) continue;
      let tallest = 0;
      for (const [c, value] of (data[r] ?? []).entries()) {
        if (!value || value.t === "z") continue;
        const look = lookOf(r, c);
        const points = look?.font.size ?? basePoints;
        const line = letters.pitch(points, look);
        tallest = Math.max(tallest, letters.row(points, look));
        const words = value.w ?? (value.v == null ? "" : String(value.v));
        const span = spans.get(`${r},${c}`);
        if (fixed || !look || value.t !== "s" || !(look.wrap || words.includes("\n")) || (span && (!google || span[0] > 1))) continue;
        // Words broken only where they say so are as many lines as they have.
        if (!look.wrap) {
          tallest = Math.max(tallest, wordsTall(words.split("\n").length, line, google, letters));
          continue;
        }
        const [room, shown] = [roomOf(r, c, look), sizeOf(look)];
        const wide = room + (google ? 3 : 1);
        if (wide <= 0 || (!words.includes("\n") && oneLine(words, look, shown, room))) continue;
        // As wide as the cell's words stand in it: its width but for its 2px at each side and the line at its start, and
        // the office's room inside.
        const sized = Object.assign(document.createElement("div"), { textContent: words });
        if (look !== base) Object.assign(sized.style, look.font.css);
        const inside = google ? ` - ${WRAP_INSIDE}` : "";
        Object.assign(sized.style, { inlineSize: `calc(${wide}px - var(--grid-line)${inside})`, lineHeight: `${line}px`, whiteSpace: "pre-wrap", overflowWrap: "anywhere" });
        if (look.font.shift) sized.style.fontSize = `${shown}${letters.unit}`;
        if (google) keep(sized, r, c, look);
        sizer.append(sized);
        asked.push([r, sized, line]);
      }
      needs.set(r, tallest);
    }
    if (!asked.length) return;
    grid.append(sizer);
    for (const [r, sized, line] of asked) needs.set(r, Math.max(needs.get(r), wordsTall(Math.round((letters.unit === "px" ? sized.getBoundingClientRect().height : sized.offsetHeight) / line), line, google, letters)));
    sizer.remove();
  };
  return {
    of(r) {
      if (!data[r]) return 0;
      if (!needs.has(r)) read(r);
      return needs.get(r);
    },
    ahead(from, to) {
      if (to > from) read(from, to + 1);
    },
    forget(r) {
      needs.delete(r);
    },
    keep,
  };
}

// How tall lines of words stand a row: the office's sheets 1px more than the lines, a page's embed 4px where they are more
// than one; a drive's preview its lines, a fraction of a pixel apart, rounded, and 1px.
function wordsTall(lines, line, google, letters) {
  if (lines < 2) return 0;
  if (letters.unit === "px") return Math.round(lines * line) + 1;
  return lines * line + (google ? 1 : 4);
}
