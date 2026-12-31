// The cells of a sheet chosen at once in the light view (light-sheet-grid.js): dragged over with the mouse from the cell
// pressed, in the office's sheets, as in its editor's — words picked from cell to cell run on as lines do, and are those of
// no cells there —, up to the one pressed with ⇧ held, or a named range gone to. A merged cell is in it whole. Its cells
// are lit as they come to be drawn.

/** How much of the way a pointer past the cells' edge is from it they are scrolled at each picture. */
const SCROLLS = 0.2;
/** A pointer goes no further than the window, on a screen it fills: this near its edge it is past the cells. */
const EDGE = 6;

/**
 * Of the grid whose merged cells are `merges`: `cells` those drawn, `rows` and `letters` their rows and columns' heads, `lineOf` a row's line,
 * `choose` chooses a cell alone. `drags`, the mouse chooses them.
 */
export function sheetRange({ grid, merges, cells, rows, letters, lineOf, choose, drags }) {
  // From the cell it began in (`from`) to the one it goes to, and the rows and columns that takes.
  let range = null;
  const lit = new Set();
  // The cell chosen alone has its row's and its column's lit already, and keeps them.
  const lightHead = (head) => head && !head.classList.contains("lit") && (head.classList.add("lit"), lit.add(head));
  const light = (cell, r, c) => {
    if (!range || r < range.r || r > range.to.r || c < range.c || c > range.to.c) return;
    for (let n = 0; n < cell.rowSpan; n += 1) lightHead(rows[lineOf(r) + n]?.cells[0]);
    for (let n = 1; n <= cell.colSpan; n += 1) lightHead(letters.cells[c + n]);
    cell.classList.add("in-range");
    // The edges its line runs along.
    const [down, across] = [r + cell.rowSpan - 1, c + cell.colSpan - 1];
    cell.dataset.edge = [r === range.r && "top", down >= range.to.r && "foot", c === range.c && "start", across >= range.to.c && "end"].filter(Boolean).join(" ");
    lit.add(cell);
  };
  const clear = () => {
    range = null;
    for (const cell of lit) (cell.classList.remove("in-range", "lit"), delete cell.dataset.edge);
    lit.clear();
  };
  /** The rows and columns from one cell to another, with all of the merged cells they are of. */
  const around = (one, other) => {
    const box = { r: Math.min(one.r, other.r), c: Math.min(one.c, other.c), to: { r: Math.max(one.r, other.r), c: Math.max(one.c, other.c) } };
    for (let grew = true; grew;) {
      grew = false;
      for (const { s, e } of merges) {
        if (s.r > box.to.r || e.r < box.r || s.c > box.to.c || e.c < box.c) continue;
        if (s.r >= box.r && e.r <= box.to.r && s.c >= box.c && e.c <= box.to.c) continue;
        Object.assign(box, { r: Math.min(box.r, s.r), c: Math.min(box.c, s.c), to: { r: Math.max(box.to.r, e.r), c: Math.max(box.to.c, e.c) } });
        grew = true;
      }
    }
    return box;
  };
  const set = (one, to, from = one) => {
    clear();
    const box = around(one, to), alone = cells.get(`${box.r},${box.c}`);
    // A cell alone, merged or not, is chosen as one.
    if (alone && box.r + alone.rowSpan - 1 >= box.to.r && box.c + alone.colSpan - 1 >= box.to.c) return;
    range = { ...box, from };
    for (let r = range.r; r <= range.to.r; r += 1) for (let c = range.c; rows[lineOf(r)] && c <= range.to.c && letters.cells[c + 1]; c += 1) {
      const cell = cells.get(`${r},${c}`);
      if (cell) light(cell, r, c);
    }
  };

  // --- dragged over ---
  let drag = null, pressed = false;
  const placeOf = (td) => (td ? { r: Number(td.dataset.r), c: Number(td.dataset.c) } : null);
  /** The cells' part of the window; and how much larger the sheet is shown, by which its own sizes are others than the window's. */
  const inside = () => {
    const { left, top, width } = grid.getBoundingClientRect(), corner = letters.cells[0].getBoundingClientRect(), fromRight = grid.dir === "rtl";
    const scale = width / grid.offsetWidth || 1, start = left + grid.clientLeft * scale, end = start + grid.clientWidth * scale;
    return {
      scale,
      left: Math.max(fromRight ? start : Math.max(start, corner.right), EDGE), right: Math.min(fromRight ? Math.min(end, corner.left) : end, innerWidth - EDGE),
      top: Math.max(top, corner.bottom), foot: Math.min(top + (grid.clientTop + grid.clientHeight) * scale, innerHeight - EDGE),
    };
  };
  /** The range goes to the cell under the pointer, or the nearest to it, the sheet scrolled while it is past the cells. */
  const follow = () => {
    drag.picture = 0;
    const { left, right, top, foot, scale } = inside(), { x, y } = drag;
    const past = (at, low, high) => (at < low ? at - low : at > high ? at - high : 0);
    const [across, down] = [past(x, left, right), past(y, top, foot)];
    if (across || down) {
      const by = (far) => (Math.trunc(far * SCROLLS) || Math.sign(far)) / scale;
      grid.scrollBy(by(across), by(down));
      drag.picture = requestAnimationFrame(follow);
    }
    const [atX, atY] = [Math.min(Math.max(x, left + 1), right - 1), Math.min(Math.max(y, top + 1), foot - 1)];
    const to = placeOf(document.elementsFromPoint(atX, atY).find((one) => one instanceof HTMLTableCellElement && one.dataset.r && grid.contains(one)));
    if (!to || (to.r === drag.to.r && to.c === drag.to.c)) return;
    drag.to = to;
    set(drag.from, to);
  };
  const onMove = (event) => {
    if (!drag || event.pointerId !== drag.pointer) return;
    if (!(event.buttons & 1)) return ends();
    Object.assign(drag, { x: event.clientX, y: event.clientY });
    if (drag.picture) return;
    follow();
  };
  const ends = () => {
    if (drag?.picture) cancelAnimationFrame(drag.picture);
    drag = null;
    removeEventListener("pointermove", onMove, true);
    removeEventListener("pointerup", ends, true);
    removeEventListener("pointercancel", ends, true);
  };
  /** Begins at a press on a cell; `chosen` is the cell chosen by then, which ⇧ goes on from. */
  const press = (event, chosen) => {
    pressed = false;
    const td = event.target.closest?.("td");
    if (!drags || event.pointerType !== "mouse" || event.button !== 0 || !td?.dataset.r) return;
    pressed = true;
    ends();
    const at = placeOf(td), from = event.shiftKey ? chosen ?? at : at;
    if (from === at) choose(at.r, at.c);
    else set(from, at);
    drag = { pointer: event.pointerId, x: event.clientX, y: event.clientY, from, to: at, picture: 0 };
    addEventListener("pointermove", onMove, true);
    addEventListener("pointerup", ends, true);
    addEventListener("pointercancel", ends, true);
  };
  return {
    now: () => range,
    set, clear, light, press,
    /** Whether the mouse chose by the last press, whose click chooses nothing more. */
    pressed: () => pressed,
    /** A cell drawn anew in another's place. */
    again: (old, cell, r, c) => lit.delete(old) && light(cell, r, c),
    stop: ends,
  };
}
