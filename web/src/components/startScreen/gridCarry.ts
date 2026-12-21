import { edgeScrollSpeed } from "@/lib/edgeAutoScroll";
import { prefersReducedMotion } from "@/lib/motion";
import { drawAt, nearestSlot, readSlots, watchSlots, type GridSlots, type Slot } from "./gridSlots";

// A place of the start screen carried by the pointer: it goes with it, tilted
// a little, the others make way, and a dashed mark shows where it lands.
// Two carries share it. One within the grid (carryInGrid) takes the cell
// itself. One out of the hidden apps' window (carryOutOfWindow) takes a copy
// of its icon over everything, the window getting out of the way once the
// pointer leaves it, and opens a place among the grid's cells where it would
// land.

type Point = { clientX: number; clientY: number };

/** A carry under way: it follows each move, and ends landing somewhere or put back. */
export type Carry = {
  move(at: Point): void;
  /** Lets it go: where it lands among the places moved, or null where it goes back. */
  drop(): { to: number } | null;
  /** Puts it back where it was (Escape, a press taken away). */
  cancel(): void;
};

const SETTLE_MS = 160;

const scrollerOf = (element: HTMLElement): HTMLElement | null => {
  for (let at = element.parentElement; at; at = at.parentElement) {
    const { overflowY } = getComputedStyle(at);
    if (overflowY === "auto" || overflowY === "scroll") return at;
  }
  return null;
};

/**
 * Scrolls the screen while the pointer carries a place near its top or foot
 * (edgeScrollSpeed), and has `place` draw the carry again as it does.
 */
function scrolling(grid: HTMLElement, place: () => void) {
  const scroller = scrollerOf(grid);
  let at: Point | null = null, frame = 0, last = 0;
  const speedNow = () => {
    if (!scroller || !at) return 0;
    const box = scroller.getBoundingClientRect();
    const down = edgeScrollSpeed(box.bottom - at.clientY, box.height);
    if (down > 0) return scroller.scrollTop + scroller.clientHeight < scroller.scrollHeight ? down : 0;
    return scroller.scrollTop > 0 ? -edgeScrollSpeed(at.clientY - box.top, box.height) : 0;
  };
  const step = (now: number) => {
    frame = 0;
    const speed = speedNow();
    if (!speed || !scroller) {
      last = 0;
      return;
    }
    scroller.scrollTop += (speed * Math.min(50, last ? now - last : 16)) / 1000;
    last = now;
    place();
    frame = window.requestAnimationFrame(step);
  };
  return {
    follow(next: Point) {
      at = next;
      if (!frame && speedNow()) frame = window.requestAnimationFrame(step);
    },
    stop() {
      at = null;
      if (frame) window.cancelAnimationFrame(frame);
      frame = 0;
    },
  };
}

/** The dashed mark of where a carried place lands, the grid's own last child. */
function showMark(grid: HTMLElement, slot: Slot | null) {
  const mark = grid.querySelector<HTMLElement>(":scope > [data-start-mark]");
  if (!mark) return;
  if (!slot) {
    delete mark.dataset.shown;
    return;
  }
  mark.style.transform = `translate(${slot.left}px, ${slot.top}px)`;
  mark.style.width = `${slot.width}px`;
  mark.dataset.shown = "";
}

function clear(grid: HTMLElement, { cells }: GridSlots) {
  delete grid.dataset.carrying;
  for (const cell of cells) {
    cell.style.transform = "";
    delete cell.dataset.carried;
  }
  showMark(grid, null);
}

/**
 * Carries a cell of the grid among the first `count` of its cells, those the
 * person moves. `start` is where it was pressed.
 */
export function carryInGrid(grid: HTMLElement, cell: HTMLElement, count: number, start: Point): Carry | null {
  const read = readSlots(grid);
  const { cells } = read;
  let slots: readonly Slot[] = read.slots;
  const from = cells.indexOf(cell);
  if (from < 0 || from >= count) return null;
  const pressedAt = grid.getBoundingClientRect();
  // Where in the cell it is held, by its size: the same point of it stays under the pointer in a cell of another.
  const held = { x: (start.clientX - pressedAt.left - slots[from].left) / slots[from].width, y: start.clientY - pressedAt.top - slots[from].top };
  let at: Point = start, to = from;
  grid.dataset.carrying = "";
  cell.dataset.carried = "";
  const place = () => {
    // The grid's own place is read each time: the screen may have scrolled under the pointer.
    const now = grid.getBoundingClientRect();
    const left = at.clientX - now.left - held.x * slots[from].width, top = at.clientY - now.top - held.y;
    cell.style.transform = `translate(${left - slots[from].left}px, ${top - slots[from].top}px)`;
    const next = nearestSlot(slots, count, left + slots[from].width / 2, top + slots[from].height / 2);
    if (next === to) return;
    to = next;
    makeWay();
  };
  const makeWay = () => {
    cells.slice(0, count).forEach((each, index) => {
      if (index === from) return;
      const among = index < from ? index : index - 1;
      drawAt(each, slots[index], slots[among < to ? among : among + 1]);
    });
    showMark(grid, slots[to]);
  };
  showMark(grid, slots[from]);
  place();
  const scroll = scrolling(grid, place);
  const stopWatching = watchSlots(grid, (again) => {
    slots = again;
    makeWay();
    place();
  });
  return {
    move(next) {
      at = next;
      place();
      scroll.follow(next);
    },
    drop() {
      scroll.stop();
      stopWatching();
      clear(grid, read);
      return to === from ? null : { to };
    },
    cancel() {
      scroll.stop();
      stopWatching();
      settle(cell, () => clear(grid, read));
    },
  };
}

/** A cell put back slides home before the grid is as it was. */
function settle(cell: HTMLElement, then: () => void) {
  if (prefersReducedMotion()) {
    then();
    return;
  }
  cell.style.transition = `transform ${SETTLE_MS}ms ease`;
  cell.style.transform = "";
  window.setTimeout(() => {
    cell.style.transition = "";
    then();
  }, SETTLE_MS);
}

/**
 * Carries a hidden app out of its window: `panel` is the window, `layer` what
 * holds it with its shade, marked `data-carried-out` while the pointer is
 * outside the window, and `grid` the start screen's, whose first `count`
 * cells the person moves. Let go over the grid it lands there; within the
 * window, or nowhere, it goes back.
 */
export function carryOutOfWindow({ grid, count, cell, panel, layer, start }: {
  grid: HTMLElement;
  count: number;
  cell: HTMLElement;
  panel: HTMLElement;
  layer: HTMLElement;
  start: Point;
}): Carry {
  const read = readSlots(grid);
  const { cells } = read;
  let slots: readonly Slot[] = read.slots;
  const home = cell.getBoundingClientRect();
  const copy = cell.cloneNode(true) as HTMLElement;
  copy.removeAttribute("data-start-cell");
  copy.setAttribute("aria-hidden", "true");
  copy.dataset.carriedCopy = "";
  Object.assign(copy.style, { left: `${home.left}px`, top: `${home.top}px`, width: `${home.width}px` });
  layer.append(copy);
  cell.dataset.carriedAway = "";
  let outside = false, to = -1, at: Point = start;
  const open = (next: number) => {
    if (next === to) return;
    to = next;
    makeWay();
  };
  const makeWay = () => {
    cells.forEach((each, index) => drawAt(each, slots[index], slots[to >= 0 && index >= to ? index + 1 : index]));
    showMark(grid, to >= 0 ? slots[to] : null);
  };
  const place = () => {
    copy.style.transform = `translate(${at.clientX - start.clientX}px, ${at.clientY - start.clientY}px)`;
    const box = panel.getBoundingClientRect();
    const left = at.clientX < box.left || at.clientX > box.right || at.clientY < box.top || at.clientY > box.bottom;
    // Once out, it stays out: the window doesn't come back over the place it is let go at.
    if (left && !outside) {
      outside = true;
      layer.dataset.carriedOut = "";
      grid.dataset.carrying = "";
    }
    if (!outside) return;
    const now = grid.getBoundingClientRect();
    open(nearestSlot(slots, Math.min(count + 1, slots.length), at.clientX - now.left, at.clientY - now.top));
  };
  const scroll = scrolling(grid, place);
  const stopWatching = watchSlots(grid, (again) => {
    slots = again;
    makeWay();
    place();
  });
  const end = () => {
    scroll.stop();
    stopWatching();
    copy.remove();
    delete cell.dataset.carriedAway;
    delete layer.dataset.carriedOut;
    clear(grid, read);
  };
  return {
    move(next) {
      at = next;
      place();
      if (outside) scroll.follow(next);
    },
    drop() {
      end();
      return outside && to >= 0 ? { to } : null;
    },
    cancel: end,
  };
}
