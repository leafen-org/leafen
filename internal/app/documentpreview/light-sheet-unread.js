// Rows of a sheet in the light view (light-sheet-grid.js) drawn before their words were read: going to a far cell, the
// rows before it but the view's worth round it are drawn at their file's heights, so the far cell comes at once. Their
// words are read afterwards, a hundred rows a turn once a frame is shown, the nearest the view first, and at once for
// those the view comes to before then. A row that grows above the view moves the view down with it: nothing seen moves.

const ROWS_READ = 100;

/**
 * unreadRows keeps the lines drawn before their words were read (`mark`) and gives each its height once they are: a
 * turn at a time once frames are shown, those round the view at once (`near`), a line's before its cells are drawn
 * (`settle`), and those round a cell before it is scrolled to (`around`). `heightOf` is a row's height with its words
 * read; `read` reads the words of rows from one to another in one layout; `lineAt` is the line at a height of the
 * sheet; `zoomOf` the sheet's zoom; `grow` takes what the sheet grew by; `stopped` says the sheet is no longer shown.
 */
export function unreadRows({ grid, rows, rowAt, heightOf, read, lineAt, zoomOf, grow, afterFrame, stopped }) {
  const unread = new Set();
  // The highest line not yet read, from which the next turn reads down.
  let next = -1;
  const settle = (from, to) => {
    const lines = [];
    for (let line = Math.max(0, from); line < to; line += 1) if (unread.has(line)) lines.push(line);
    if (!lines.length) return;
    read(rowAt(lines[0]), rowAt(lines.at(-1)));
    // What grows above the line at the view's top is taken off the view's scroll, so that line stays where it is.
    const top = lineAt(grid.scrollTop / zoomOf());
    let above = 0;
    for (const line of lines) {
      unread.delete(line);
      const [was, now] = [parseFloat(rows[line].style.height), heightOf(rowAt(line))];
      if (now === was) continue;
      rows[line].style.height = `${now}px`;
      grow(now - was);
      if (line < top) above += now - was;
    }
    if (above) grid.scrollTop += above * zoomOf();
  };
  let planned = false;
  const later = () => {
    if (planned || !unread.size) return;
    planned = true;
    afterFrame().then(() => {
      planned = false;
      if (stopped() || !grid.isConnected) return;
      while (next >= 0 && !unread.has(next)) next -= 1;
      settle(next - ROWS_READ + 1, next + 1);
      next -= ROWS_READ;
      later();
    });
  };
  return {
    mark(from, to) {
      for (let line = from; line < to; line += 1) unread.add(line);
      next = Math.max(next, to - 1);
      later();
    },
    has: (line) => unread.has(line),
    // A line about to be drawn, read with the hundred after it; and those round one about to be scrolled to.
    settle: (line) => settle(line, line + ROWS_READ),
    around: (line, count) => settle(line - count, line + count + 1),
    // Those within a view's worth above the view and two below it, read before they are drawn.
    near() {
      if (!unread.size) return;
      const [top, tall] = [grid.scrollTop / zoomOf(), grid.clientHeight / zoomOf()];
      settle(lineAt(top - tall), lineAt(top + tall * 2) + 1);
    },
  };
}
