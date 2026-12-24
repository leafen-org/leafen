// A workbook's formulas as the calculator that works them out is given them (light-formulas-worker.js), and what each
// looks at. The names a workbook gives to ranges, numbers and formulas are put in their place: the calculator takes no
// name that isn't in Latin letters, nor one for a number. Where a cell couldn't be worked out, neither is any that
// looks at it, through others too: IFERROR and its kind would show such a one as worked out.

const ROWS = 1048576;
const COLUMNS = 16384;

// The pieces of a formula, tried in this order where the last one ended.
const PIECES = [
  ["text", /"(?:[^"]|"")*"/uy],
  ["sheet", /(?:'(?:[^']|'')+'|[\p{L}_][\p{L}\p{N}_.]*(?::[\p{L}_][\p{L}\p{N}_.]*)?)!/uy],
  ["columns", /\$?[A-Za-z]{1,3}:\$?[A-Za-z]{1,3}(?![\p{L}\p{N}_.(!])/uy],
  ["rows", /\$?\d+:\$?\d+(?![\p{L}\p{N}_.])/uy],
  ["cell", /\$?[A-Za-z]{1,3}\$?[1-9]\d{0,6}(?![\p{L}\p{N}_.(!])/uy],
  ["number", /\d+\.?\d*(?:[eE][+-]?\d+)?|\.\d+(?:[eE][+-]?\d+)?/uy],
  ["word", /[\p{L}_\\][\p{L}\p{N}_.\\?]*/uy],
  ["bracket", /\[[^\]]*\]/uy],
  ["error", /#[A-Z][A-Z0-9/]*[!?]?/uy],
  ["space", /\s+/uy],
  ["sign", /[^]/uy],
];

/** A formula in its pieces, each a kind and its text. */
export function piecesOf(formula) {
  const pieces = [];
  for (let at = 0; at < formula.length;) {
    for (const [kind, shape] of PIECES) {
      shape.lastIndex = at;
      const found = shape.exec(formula);
      if (!found) continue;
      pieces.push({ kind, text: found[0] });
      at = shape.lastIndex;
      break;
    }
  }
  return pieces;
}

const columnOf = (letters) => [...letters.toUpperCase()].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0) - 1;

const WORDED = new Set(["VALUE", "DATEVALUE", "TIMEVALUE", "NUMBERVALUE", "TEXT", "FIXED", "DOLLAR"]);
// Words that are all a number or a day, with a mark in it that regions write otherwise: "1.5", ">1,5", "1/2/2020".
const MARKED = /^\s*(?:[<>]=?|<>|=)?\s*[-+(]*\p{Sc}?\s*\d[\d\s]*(?:[.,:/-][\d\s]*)+(?:%|\p{Sc}|[AP]M)?\)?\s*$/iu;

/** Whether a formula reads or writes a number or a day in words, which a workbook's own region has its way of. */
export const readsWords = (formula) => piecesOf(formula).some(({ kind, text }) =>
  kind === "word" ? WORDED.has(text.toUpperCase()) : kind === "text" && MARKED.test(text.slice(1, -1)));

/** The cells a piece names, from its first to its last, rows and columns counted from 0. */
export function placeOf({ kind, text }) {
  const bare = text.replace(/\$/gu, "");
  if (kind === "cell") {
    const [, letters, row] = /^([A-Za-z]+)(\d+)$/u.exec(bare);
    const [r, c] = [Number(row) - 1, columnOf(letters)];
    return r < ROWS && c < COLUMNS ? [r, c, r, c] : null;
  }
  const [from, to] = bare.split(":");
  const ends = (kind === "rows" ? [Number(from) - 1, Number(to) - 1] : [columnOf(from), columnOf(to)]).sort((a, b) => a - b);
  return kind === "rows" ? [ends[0], 0, ends[1], COLUMNS - 1] : [0, ends[0], ROWS - 1, ends[1]];
}

/**
 * Makes the reader of a workbook's formulas: sheets are its sheets' names in their order, names its defined names, each
 * { name, sheet, ref } with the place of the sheet it is kept to, or null. The reader answers, for a formula of the
 * sheet at a place, the formula to work out, what it looks at — [sheet, first row, first column, last row, last column]
 * each —, and whether it may look at anything (a place it works out itself).
 */
export function formulaReader(sheets, names) {
  const places = new Map(sheets.map((name, at) => [name.toLowerCase(), at]));
  const given = new Map();
  for (const { name, sheet, ref } of names) given.set(`${sheet ?? ""}|${name.toLowerCase()}`, ref);
  const read = (formula, sheet, depth) => {
    const pieces = piecesOf(formula.replace(/_xl(?:fn|ws|udf)\./gu, ""));
    const looks = [];
    let anywhere = false;
    let text = "";
    let on = null; // the sheet a piece before this one named: its place, or -1 for what is no one sheet of this workbook
    pieces.forEach((piece, at) => {
      const next = pieces[at + 1];
      let said = piece.text;
      if (piece.kind === "sheet") {
        const name = said.slice(0, -1).replace(/^'|'$/gu, "").replace(/''/gu, "'");
        on = places.get(name.toLowerCase()) ?? -1;
        text += said;
        return;
      }
      if (["cell", "rows", "columns"].includes(piece.kind)) {
        const place = placeOf(piece);
        // The second end of a range is on the sheet its first is on, and stretches it.
        const before = pieces[at - 1]?.text === ":" && pieces[at - 2]?.kind === "cell" ? looks.at(-1) : null;
        if (!place || on === -1) anywhere = true;
        else if (before && piece.kind === "cell") {
          const [, r, c] = before;
          before.splice(1, 4, Math.min(r, place[0]), Math.min(c, place[1]), Math.max(r, place[2]), Math.max(c, place[3]));
        } else looks.push([on ?? sheet, ...place]);
      } else if (piece.kind === "word") {
        const word = said.toLowerCase();
        if (next?.text === "(") anywhere ||= word === "indirect" || word === "offset";
        else if (next?.kind === "bracket") anywhere = true;
        else if (word !== "true" && word !== "false") {
          const ref = given.get(`${on ?? sheet}|${word}`) ?? given.get(`|${word}`);
          if (ref === undefined || depth > 8) anywhere = true;
          else {
            const meant = read(ref.replace(/^=/u, ""), sheet, depth + 1);
            looks.push(...meant.looks);
            anywhere ||= meant.anywhere;
            // In place of "Sheet!name" too: what it means names its own sheet.
            if (on !== null) text = text.slice(0, -pieces[at - 1].text.length);
            said = /^[^"()]+![^"(),+\-*/&<>= ]+$/u.test(meant.text) ? meant.text : `(${meant.text})`;
          }
        }
      } else if (piece.kind === "bracket" || (piece.text === ":" && !(pieces[at - 1]?.kind === "cell" && ["cell", "sheet"].includes(next?.kind)))) anywhere = true;
      on = null;
      text += said;
    });
    return { text, looks, anywhere };
  };
  return (formula, sheet) => read(formula, sheet, 0);
}

/**
 * Adds to the cells that couldn't be worked out (their keys, `${sheet},${row},${column}`) every formula that looks at
 * one, through others too. formulas are { key, looks, anywhere }. False where there is too much to look through.
 */
export function spread(formulas, failed) {
  if (!failed.size) return true;
  const single = new Map();
  const wide = [];
  const left = [...failed];
  const fail = ({ key }) => {
    if (failed.has(key)) return;
    failed.add(key);
    left.push(key);
  };
  for (const formula of formulas) {
    // One that may look anywhere may look at it.
    if (formula.anywhere) fail(formula);
    for (const look of formula.looks) {
      const [sheet, r, c, toRow, toColumn] = look;
      if (r !== toRow || c !== toColumn) wide.push([look, formula]);
      else {
        const key = `${sheet},${r},${c}`;
        if (!single.has(key)) single.set(key, []);
        single.get(key).push(formula);
      }
    }
  }
  let turns = 0;
  while (left.length) {
    const key = left.pop();
    single.get(key)?.forEach(fail);
    if ((turns += wide.length) > 30_000_000) return false;
    const [sheet, row, column] = key.split(",").map(Number);
    for (const [[on, r, c, toRow, toColumn], formula] of wide) {
      if (on === sheet && row >= r && row <= toRow && column >= c && column <= toColumn) fail(formula);
    }
  }
  return true;
}
