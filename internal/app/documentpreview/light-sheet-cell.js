// What a cell of a sheet draws in the light view (light-sheet-grid.js): its words in its format, how far they run on and
// how much of them it shows, and what else it has beside them (light-sheet-more.js).
import { dressCell, placeWords, standNumber, wordsFromTop } from "./light-looks.js";
import { WRAP_INSIDE } from "./light-sheet-rows.js";

// What a cell's words say.
export const wordsOf = (value) => (value && value.t !== "z" ? value.w ?? (value.v == null ? "" : String(value.v)) : "");

/** Answers what draws the cell at a row and column of the grid whose cells (`data`), merged ones (`spans`), lines, formats and sizes these are; each drawn is kept in `cells`. */
export function cellDrawer({ data, spans, cells, lines, looks, lookOf, basePoints, rowHeight, columnWidth, empty, lastColumns, letters, byWords, fromRight, google, used, dress }) {
  // A cell's words sit at its foot and are cut at its edges, so a row keeps its height and a column its width; a
  // number too wide shows its front. Words run on over the empty cells after theirs, up to the next cell with
  // something in it, as Excel's do.
  return (r, c) => {
    const td = document.createElement("td");
    const value = data[r]?.[c];
    const span = spans.get(`${r},${c}`);
    if (span) [td.rowSpan, td.colSpan] = span;
    td.dataset.r = String(r);
    td.dataset.c = String(c);
    cells.set(`${r},${c}`, td);
    // A hidden column's cells hold nothing, as it is none wide; one merged across columns shown is drawn.
    if (!columnWidth(c) && !(span?.[1] > 1)) return td;
    const look = lookOf(r, c);
    if (looks) dressCell(td, look, lookOf(r, c - 1), lookOf(r - 1, c));
    let tall = 0;
    for (let i = 0; i < (span?.[0] ?? 1); i += 1) tall += rowHeight(lines.rowAt(lines.lineOf(r) + i));
    // What its words and the line over them leave the row at its height: a thick line takes of the words, not of the row.
    const line = td.style.borderBlockStartWidth;
    const over = line ? `max(${line}, var(--cell-over))` : "var(--cell-over)";
    const wordsRoom = `calc(${tall}px - ${over})`;
    // Its own letters, where its format's aren't the sheet's.
    if (look && look !== looks.base && ((value && value.t !== "z") || value?.f)) Object.assign(td.style, look.font.css);
    // A formula cell keeps its formula, which the view of formulas (the root's show-formulas, light.css) shows in
    // its place, cut at the same height as its words.
    if (value?.f) {
      td.dataset.formula = `=${value.f}`;
      td.style.setProperty("--formula-room", wordsRoom);
    }
    if (value && value.t !== "z") {
      const words = Object.assign(document.createElement("span"), { textContent: wordsOf(value) });
      // Words read their own way in a sheet from the right, an English line with its full stop at its end.
      if (fromRight) words.replaceChildren(Object.assign(document.createElement("bdi"), { textContent: words.textContent }));
      td.dataset.t = value.t;
      td.append(words);
      words.style.maxHeight = wordsRoom;
      // Words placed in their cell or wrapped in it stay in it.
      const stays = look && (look.wrap || (look.horizontal && look.horizontal !== "left" && look.horizontal !== "general"));
      let room = 0;
      for (let next = c + 1; value.t === "s" && !span && !stays && words.textContent && next < lastColumns && empty(r, next) && room < 4096; next += 1) {
        room += columnWidth(next);
      }
      if (room) {
        words.style.maxWidth = `${columnWidth(c) - 3 + room}px`;
        td.classList.add("spill");
      }
      if (look) placeWords(td, words, look);
      if (value.t !== "s") standNumber(words, value.t, look?.horizontal, fromRight);
      // Words on more lines than one step down by whole pixels, and the office's sheets wrap them 7px narrower than
      // their column (light-sheet-rows.js).
      const points = look?.font.size ?? basePoints;
      const lined = Boolean(look) && value.t === "s" && (look.wrap || words.textContent.includes("\n"));
      const pitch = letters.pitch(points, look);
      if (lined) words.style.lineHeight = `${pitch}px`;
      if (lined && google && look.wrap) byWords.keep(words, r, c, look).style.marginInlineEnd = WRAP_INSIDE;
      if (google) wordsFromTop(words, look?.vertical, lined, (lined ? pitch : used ? letters.row(points, look) - 1 : (points * 4 / 3) * 1.2) + letters.below, tall, over);
    }
    dress?.(td, r, c, value);
    return td;
  };
}
