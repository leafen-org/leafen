// Where a cell of a sheet links, for the page that shows it to one who reads (light-sheet.js sheetRead.link): the link
// the file keeps with the cell, or the one its HYPERLINK formula makes; and where what stands over the cells does
// (light-sheet-drawing.js). The sheet draws nothing of it: whether an address someone else wrote may be opened, and how,
// is the page's to say.
import { namesOf, rangeOf } from "./light-sheet-tools.js";

/** The first of a call's arguments, as written: up to the comma or the bracket that ends it. */
function firstArgument(formula) {
  const call = /^\s*(?:_xlfn\.)?HYPERLINK\s*\(/iu.exec(formula);
  if (!call) return null;
  let deep = 0;
  for (const part of formula.slice(call[0].length).matchAll(/"(?:[^"]|"")*"|'(?:[^']|'')*'|[^"']/gu)) {
    if (deep === 0 && (part[0] === "," || part[0] === ";" || part[0] === ")")) return formula.slice(call[0].length, call[0].length + part.index);
    if (part[0] === "(") deep += 1;
    if (part[0] === ")") deep -= 1;
  }
  return null;
}

/** What words, numbers and cells joined with & say; null for what takes more than that to work out. */
function joined(XLSX, book, ws, written) {
  const parts = [...written.matchAll(/\s*(?:"((?:[^"]|"")*)"|(\d+(?:\.\d+)?)|(?:(?:'((?:[^']|'')+)'|([^\s"'&!()]+))!)?(\$?[A-Z]{1,3}\$?\d+))\s*(&|$)/giuy)];
  if (!parts.length || parts.reduce((length, [whole]) => length + whole.length, 0) !== written.length) return null;
  return parts.map(([, words, number, quoted, plain, cell]) => {
    if (words !== undefined) return words.replace(/""/gu, "\"");
    if (number !== undefined) return number;
    const name = quoted?.replace(/''/gu, "'") ?? plain;
    const sheet = name === undefined ? ws : book.Sheets[name];
    const { r, c } = XLSX.utils.decode_cell(cell.replace(/\$/gu, "").toUpperCase());
    return String(sheet?.["!data"]?.[r]?.[c]?.v ?? "");
  }).join("");
}

/** The place in the workbook an address within it (#…) names: a cell or a range, of the sheet named or of the one shown, or a name's. */
function placeIn(XLSX, book, shown, address) {
  const said = address.trim();
  const named = namesOf(book).find(({ name, sheet }) => name.toLowerCase() === said.toLowerCase() && (sheet === null || sheet === shown));
  const ref = named?.ref ?? (said.includes("!") ? said : `'${shown.replace(/'/gu, "''")}'!${said}`);
  const place = rangeOf(XLSX, ref);
  const at = place ? book.SheetNames.indexOf(place.sheet) : -1;
  return at < 0 || book.Workbook?.Sheets?.[at]?.Hidden ? null : { ref, words: `${place.sheet}!${place.shown}` };
}

/** Where cell r, c of sheet `ws`, named `shown`, links: `to` an address as the file has it, or a `place` in the workbook; null where nowhere. */
export function linkOf(XLSX, book, ws, shown, r, c) {
  const cell = ws?.["!data"]?.[r]?.[c];
  const address = cell?.f && !cell.l ? firstArgument(cell.f) : null;
  return leadsOf(XLSX, book, shown, address === null ? cell?.l?.Target : joined(XLSX, book, ws, address));
}

/** Where an address a link of sheet `shown` has leads: `to` it as the file has it, or a `place` in the workbook; null where nowhere. */
export function leadsOf(XLSX, book, shown, address) {
  const to = address?.trim();
  if (!to) return null;
  if (!to.startsWith("#")) return { to };
  const place = placeIn(XLSX, book, shown, to.slice(1));
  return place && { place };
}
