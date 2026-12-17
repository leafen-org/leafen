// Where a sheet's cells went, between two of its saves: a row put in above a
// cell, a column beside it or a cut and a paste gives its text another
// address, and what is known of it by its address is then another cell's.
// Rows and columns are followed by what they hold: one whose contents no
// other has is found again wherever it went, and one between two such goes
// as far as they did.

/** A reference's column and row, as numbers from 1. */
function place(ref) {
  let column = 0, at = 0;
  for (let code = ref.charCodeAt(0); code >= 65 && code <= 90; code = ref.charCodeAt(++at)) column = column * 26 + code - 64;
  return [column, Number(ref.slice(at)) || 0];
}

function refOf(column, row) {
  let letters = "";
  for (let left = column; left > 0; left = Math.floor((left - 1) / 26)) letters = String.fromCharCode(65 + ((left - 1) % 26)) + letters;
  return `${letters}${row}`;
}

/** What a cell holds, "" for nothing. */
const held = (cell) => (cell ? cell.text ?? cell.value ?? "" : "");

/** The columns' contents and the rows', each in order and without their places. */
function lines(cells) {
  const all = [new Map(), new Map()];
  for (const [ref, cell] of cells) {
    const words = held(cell);
    if (words === "") continue;
    const at = place(ref);
    for (const which of [0, 1]) {
      const line = all[which].get(at[which]);
      const along = at[1 - which];
      if (!line) all[which].set(at[which], { last: along, sorted: true, places: [along], words: [words] });
      else {
        // A part gives its cells in order; one that doesn't is put in order below.
        line.sorted &&= along > line.last;
        line.last = along;
        line.places.push(along);
        line.words.push(words);
      }
    }
  }
  return all.map((found) => new Map([...found].map(([at, { sorted, places, words }]) =>
    [at, (sorted ? words : places.map((along, index) => [along, words[index]]).sort((a, b) => a[0] - b[0]).map(([, word]) => word)).join("\x1f")])));
}

/** The lines no other has, by their contents, and 0 for those another has too. */
function alone(all) {
  const by = new Map();
  for (const [at, words] of all) by.set(words, by.has(words) ? 0 : at);
  return by;
}

/** A sheet's columns and its rows by their contents, what it is followed by; a save held against many is read once. */
export const linesOf = (cells) => lines(cells).map(alone);

/** Lines only one of each save has, the same in both, as [then, now] in order: those that kept their order. */
function anchors(then, there) {
  const pairs = [...then].filter(([words, at]) => at && there.get(words)).map(([words, at]) => [at, there.get(words)]).sort((a, b) => a[0] - b[0]);
  // The longest run of them still in order; a row cut and put elsewhere is left out.
  const tails = [];
  const before = pairs.map(() => -1);
  pairs.forEach(([, at], index) => {
    let low = 0, high = tails.length;
    while (low < high) {
      const middle = (low + high) >> 1;
      if (pairs[tails[middle]][1] < at) low = middle + 1;
      else high = middle;
    }
    if (low) before[index] = tails[low - 1];
    tails[low] = index;
  });
  const kept = [];
  for (let index = tails.at(-1) ?? -1; index >= 0; index = before[index]) kept.push(pairs[index]);
  return kept.reverse();
}

/** The places a line may have gone to, the likeliest first: its own where it is known, else as far as the nearest known before it and after. */
function follow(known, at) {
  let low = 0, high = known.length;
  while (low < high) {
    const middle = (low + high) >> 1;
    if (known[middle][0] < at) low = middle + 1;
    else high = middle;
  }
  const here = known[low];
  if (here?.[0] === at) return [here[1]];
  const before = known[low - 1];
  const shifts = [before ? before[1] - before[0] : 0, here ? here[1] - here[0] : before ? before[1] - before[0] : 0];
  return [...new Set(shifts)].map((shift) => at + shift).filter((to) => to > 0);
}

/** How far the lines known went, each distance once, and none. */
const shiftsOf = (known) => [...new Set([0, ...known.map(([from, to]) => to - from)])];
/** As many distances as a place's origin is looked for by; with more, every cell is followed once. */
const fewShifts = 64;

/**
 * Follows a sheet's cells from one save (`then`: its cells by reference and
 * their lines, linesOf) to a later (`now`, its cells by reference): `to(ref)`
 * is where the cell may be now, the likeliest first, and `moved(ref)` whether
 * what the later save holds at a place is what a cell of the earlier one that
 * went there held.
 */
export function followCells(then, now) {
  const [columns, rows] = linesOf(now).map((there, which) => anchors(then.lines[which], there));
  const to = (ref) => {
    const [column, row] = place(ref);
    return follow(rows, row).flatMap((toRow) => follow(columns, column).map((toColumn) => refOf(toColumn, toRow)));
  };
  /** Where a cell of the earlier save went, if what it held stands there. */
  const went = (from) => {
    const words = held(then.cells.get(from));
    return words === "" ? undefined : to(from).find((at) => held(now.get(at)) === words);
  };
  let shifts = null, came = null;
  const moved = (ref) => {
    shifts ??= [shiftsOf(columns), shiftsOf(rows)];
    if (!came && shifts[0].length * shifts[1].length <= fewShifts) {
      const [column, row] = place(ref);
      return shifts[1].some((down) => shifts[0].some((along) => column > along && row > down && went(refOf(column - along, row - down)) === ref));
    }
    came ??= new Set([...then.cells.keys()].map(went));
    return came.has(ref);
  };
  return { to, moved };
}
