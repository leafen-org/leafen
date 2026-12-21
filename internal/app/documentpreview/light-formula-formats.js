// The number format a formula's value is shown in where its cell has none of its own ("General"), as Google Sheets and
// its file viewer show one: a date function's a date, a cell's or a range's that of the cells it takes the value from,
// and a sum's that of what is added — a date less a date is a number of days, and what is multiplied or divided is plain.
// Where that isn't sure, as for a range of cells in several formats, it is plain: a number shown as a date it isn't is
// worse than one shown as it is.
import { piecesOf, placeOf } from "./light-formula-refs.js";

const OF_A_DAY = { today: "day", date: "day", edate: "day", eomonth: "day", workday: "day", "workday.intl": "day", now: "moment", time: "hour" };
// Those that answer one of the values they are given, or one like them.
const OF_A_RANGE = new Set(["sum", "average", "max", "min", "median", "large", "small", "index"]);
const OF_ITS_FIRST = new Set(["round", "roundup", "rounddown", "abs", "trunc"]);
// How many cells the ranges of one workbook's formulas are looked through for their formats.
const LOOKS_MOST = 5_000_000;

/** A run of pieces in parts, where a sign stands between them outside brackets: each part, and the sign before it. */
function parted(pieces, signs) {
  const parts = [{ sign: "", pieces: [] }];
  let depth = 0;
  for (const piece of pieces) {
    if (piece.text === "(") depth += 1;
    if (piece.text === ")") depth -= 1;
    const part = parts.at(-1);
    // A sign with nothing before it is its number's own.
    if (!depth && signs.includes(piece.text) && part.pieces.length) parts.push({ sign: piece.text, pieces: [] });
    else if (!(signs.includes(piece.text) && !part.pieces.length && piece.text !== ",")) part.pieces.push(piece);
  }
  return parts;
}

/** Whether the brackets that start at a piece close with the last one. */
function closesAtEnd(pieces, from) {
  let depth = 0;
  for (let at = from; at < pieces.length; at += 1) {
    if (pieces[at].text === "(") depth += 1;
    if (pieces[at].text === ")" && (depth -= 1) === 0) return at === pieces.length - 1;
  }
  return false;
}

/**
 * Makes what tells a formula's format: own is the format of a cell by its key (`${sheet},${row},${column}`), "" for a
 * plain one, undefined for an empty cell; filled are each sheet's filled cells, [row, column] in turn; formulas are the
 * formulas worked out, by their cells' keys, as { text, sheet }. It answers { format } — one of the file's, or "day",
 * "hour" or "moment", "" for plain — and whether the formula is a look at one empty cell, which is shown empty.
 */
export function formatTeller(places, own, filled, formulas) {
  const told = new Map();
  let left = LOOKS_MOST;
  const at = (key, depth) => {
    const format = own(key);
    if (format || !formulas.has(key) || depth > 64) return format ?? "";
    if (!told.has(key)) {
      told.set(key, ""); // one that comes round to itself
      const { text, sheet } = formulas.get(key);
      told.set(key, of(piecesOf(text).filter(({ kind }) => kind !== "space"), sheet, depth + 1));
    }
    return told.get(key);
  };
  // The one format of a range's filled cells, a column of it alone where one is named.
  const ofRange = ([sheet, r, c, toRow, toColumn], depth, column = null) => {
    if (column !== null) c = toColumn = c + column - 1;
    const cells = filled[sheet] ?? [];
    let one = null;
    if ((left -= cells.length / 2) < 0) return "";
    for (let n = 0; n < cells.length; n += 2) {
      const [row, place] = [cells[n], cells[n + 1]];
      if (row < r || row > toRow || place < c || place > toColumn) continue;
      const format = at(`${sheet},${row},${place}`, depth);
      if (one === null) one = format;
      else if (one !== format) return "";
    }
    return one ?? "";
  };
  // The cells a run of pieces names and nothing else: a cell, a range, a column or a row, with its sheet or not.
  const lookOf = (pieces, sheet) => {
    let rest = pieces;
    if (rest[0]?.kind === "sheet") {
      sheet = places.get(rest[0].text.slice(0, -1).replace(/^'|'$/gu, "").replace(/''/gu, "'").toLowerCase());
      rest = rest.slice(1);
    }
    const from = ["cell", "rows", "columns"].includes(rest[0]?.kind) ? placeOf(rest[0]) : null;
    if (!from || sheet === undefined) return null;
    if (rest.length === 1) return [sheet, ...from];
    const to = rest.length === 3 && rest[1].text === ":" && rest[2].kind === "cell" ? placeOf(rest[2]) : null;
    return to && [sheet, Math.min(from[0], to[0]), Math.min(from[1], to[1]), Math.max(from[2], to[2]), Math.max(from[3], to[3])];
  };
  const of = (pieces, sheet, depth) => {
    const parts = parted(pieces, ["+", "-"]);
    if (parts.length > 1) return ofSum(parts.map((part) => [part.sign, of(part.pieces, sheet, depth)]));
    const [{ pieces: one }] = parts;
    const look = lookOf(one, sheet);
    if (look) return ofRange(look, depth);
    if (one[0]?.text === "(" && closesAtEnd(one, 0)) return of(one.slice(1, -1), sheet, depth);
    if (one[0]?.kind !== "word" || one[1]?.text !== "(" || !closesAtEnd(one, 1)) return "";
    const name = one[0].text.toLowerCase();
    if (OF_A_DAY[name]) return OF_A_DAY[name];
    const given = parted(one.slice(2, -1), [","]).map((part) => part.pieces);
    if (OF_ITS_FIRST.has(name)) return of(given[0], sheet, depth);
    const range = lookOf(given[name === "vlookup" ? 1 : 0] ?? [], sheet);
    // Of more than one list of values, none is the one.
    if (OF_A_RANGE.has(name) && range && (given.length === 1 || !["sum", "average", "max", "min", "median"].includes(name))) return ofRange(range, depth);
    if (name === "vlookup" && range && given[2]?.length === 1 && given[2][0].kind === "number") return ofRange(range, depth, Number(given[2][0].text));
    if (name !== "if" || given.length < 2) return "";
    // Which of the two it came to isn't known: one that is words, or both alike.
    const [yes, no] = [given[1], given[2] ?? []].map((part) => (part.length === 1 && part[0].kind === "text" ? null : of(part, sheet, depth)));
    return yes === null ? no ?? "" : no === null || no === yes ? yes : "";
  };
  return (key) => {
    const { text, sheet } = formulas.get(key);
    const look = lookOf(piecesOf(text).filter(({ kind }) => kind !== "space"), sheet);
    const empty = Boolean(look) && look[1] === look[3] && look[2] === look[4] && own(look.slice(0, 3).join()) === undefined;
    return { empty, format: at(key, 0) };
  };
}

// ofSum is the format of what is added up, [sign, format] each.
function ofSum(parts) {
  const formats = parts.map(([, format]) => format);
  const said = [...new Set(formats.filter(Boolean))];
  const days = parts.filter(([, format]) => isDay(format));
  if (days.length > 1 || (days.length && parts.some(([sign, format]) => sign === "-" && isDay(format)))) return "";
  if (said.length === 2 && said.includes("day") && said.includes("hour")) return "moment";
  return said.length === 1 ? said[0] : "";
}

// A date's own format, in the file's words for one: its day, month or year outside what it quotes.
const isDay = (format) => format === "day" || format === "moment" || /[dy]/iu.test(format.replace(/"[^"]*"|\\.|\[[^\]]*\]/gu, "").replace(/general/iu, ""));
