// The rows and columns a sheet hides, in the light view of a sheet (light-sheet-grid.js). Each original draws none of
// them, none tall and none wide, and their cells nowhere; what is beside them differs:
// - Notion's preview, which a page's embed follows, skips their numbers and letters, and an arrow key goes to a cell of
//   theirs all the same, which the formula bar alone shows.
// - Google's sheets, which the office follows, skip their numbers and letters, mark the rows and columns shown beside
//   them, and an arrow key passes over them.
// - Google Drive's preview, which the drive follows, numbers and letters the rows and columns shown one after another,
//   as if the hidden ones weren't there.

/**
 * shownRows are the lines of a sheet's first `rows` rows but those it hides (`hidden`, in order), which are no line. A
 * cell merged down over some of them is drawn over those of its rows shown, which stand together (`merges`).
 */
export function shownRows(rows, hidden, merges) {
  // How many of the hidden rows are `before` one: those first in their order, as it says of each.
  const leading = (before) => {
    let [low, high] = [0, hidden.length];
    while (low < high) {
      const middle = (low + high) >> 1;
      if (before(middle)) low = middle + 1;
      else high = middle;
    }
    return low;
  };
  // The rows hidden before row r; and the row of a line, past each hidden one with fewer rows shown before it
  // (hidden[i] - i of them) than the line has.
  const before = (r) => leading((i) => hidden[i] < r);
  const rowAt = (line) => line + leading((i) => hidden[i] - i <= line);
  const isHidden = (r) => hidden[before(r)] === r;
  const lineOf = (r) => (isHidden(r) ? -1 : r - before(r));
  const count = rows - hidden.length;
  return {
    count,
    rowAt,
    lineOf,
    wordsAt: () => null,
    // The row shown `by` lines on from one; from a hidden one, the first shown that way.
    step: (r, by) => rowAt(Math.min(count - 1, Math.max(0, r - before(r) + (isHidden(r) && by > 0 ? by - 1 : by)))),
    merges: hidden.length ? merges.flatMap((merge) => {
      const [first, last] = [merge.s.r - before(merge.s.r), merge.e.r - before(merge.e.r + 1)];
      return first > last ? [] : [{ s: { r: rowAt(first), c: merge.s.c }, e: { r: rowAt(last), c: merge.e.c } }];
    }) : merges,
  };
}

/** hiddenRowsOf lists, in order, the rows of a sheet's first `rows` the file hides. */
export function hiddenRowsOf(ws, rows) {
  const hidden = [];
  ws["!rows"]?.forEach((row, r) => row?.hidden && r < rows && hidden.push(r));
  return hidden;
}

