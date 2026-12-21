// Where the cells of the start screen's grid stand while one of them is
// carried: read once as it starts, by the layout's own places, which the
// carried cell and those making way for it leave as they are — each is only
// drawn moved (transform), so nothing is laid out again till it is let go.

export type Slot = { left: number; top: number; width: number; height: number };

export type GridSlots = {
  cells: HTMLElement[];
  /** The place of each cell, and one more after the last: where the last goes when another comes into the grid. */
  slots: Slot[];
};

/** What a cell of the grid is found by; those the person moves carry their place's id in it. */
export const CELL = "[data-start-cell]";

export function readSlots(grid: HTMLElement): GridSlots {
  const cells = [...grid.querySelectorAll<HTMLElement>(`:scope > ${CELL}`)];
  const slots = cells.map((cell) => ({ left: cell.offsetLeft, top: cell.offsetTop, width: cell.offsetWidth, height: cell.offsetHeight }));
  const last = slots.at(-1);
  if (last) {
    // After the last: beside it, or the first of a line more where its line is full.
    const style = getComputedStyle(grid);
    const columns = style.gridTemplateColumns.split(" ").length;
    const across = parseFloat(style.columnGap) || 0, down = parseFloat(style.rowGap) || 0;
    const step = (style.direction === "rtl" ? -1 : 1) * (last.width + across);
    slots.push(slots.length % columns === 0 ? { ...last, left: slots[0].left, top: last.top + last.height + down } : { ...last, left: last.left + step });
  }
  return { cells, slots };
}

/**
 * Calls `changed` with the slots as they stand each time the grid is laid out
 * at another width: the window, or what holds the screen in it, was resized.
 * The cells' places are the layout's own, so those drawn moved read right.
 * Answers how to stop.
 */
export function watchSlots(grid: HTMLElement, changed: (slots: readonly Slot[]) => void): () => void {
  let width = grid.offsetWidth;
  const watch = new ResizeObserver(() => {
    if (grid.offsetWidth === width) return;
    width = grid.offsetWidth;
    changed(readSlots(grid).slots);
  });
  watch.observe(grid, { box: "border-box" });
  return () => watch.disconnect();
}

/** Draws a cell at another's place, sliding there where the grid's cells make way (StartScreen.module.css). */
export function drawAt(cell: HTMLElement, from: Slot, to: Slot) {
  const x = to.left - from.left, y = to.top - from.top;
  cell.style.transform = x || y ? `translate(${x}px, ${y}px)` : "";
}

/** The slot of the first `count` whose middle is nearest a point in the grid. */
export function nearestSlot(slots: readonly Slot[], count: number, x: number, y: number): number {
  let nearest = 0, least = Number.POSITIVE_INFINITY;
  for (let index = 0; index < count; index += 1) {
    const slot = slots[index];
    const away = Math.hypot(slot.left + slot.width / 2 - x, slot.top + slot.height / 2 - y);
    if (away < least) [nearest, least] = [index, away];
  }
  return nearest;
}
