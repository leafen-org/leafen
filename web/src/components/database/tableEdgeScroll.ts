import type { HeldWays } from "@/lib/heldEdgeScroll";
import { tableRoom } from "./tableCellReveal";

type Point = { clientX: number; clientY: number };
// How finely, and how far, a point under what lies over a table's edge looks in for a cell: past a group's stuck head
// and the column heads under it.
const LOOK = 6;
const LOOK_FAR = 240;

function cellAt(grid: HTMLElement, x: number, y: number) {
  const cell = document.elementFromPoint(x, y)?.closest<HTMLElement>("[data-table-cell]");
  return cell && grid.contains(cell) ? cell : null;
}

/**
 * The cell under the pointer; while the table scrolls under it at an edge
 * (`ways`), the nearest one in from there, the pointer standing on the heads
 * stuck over the rows, on what is under the page or past the window.
 */
export function cellNearEdge(grid: HTMLElement | null, { clientX, clientY }: Point, ways: HeldWays): HTMLElement | null {
  if (!grid) return null;
  if (!ways.x && !ways.y) return cellAt(grid, clientX, clientY);
  const scroller = grid.closest<HTMLElement>("[data-table-scroll]"), [left, right] = scroller ? tableRoom(scroller) : [0, window.innerWidth];
  const x = Math.min(Math.max(clientX, left + 1, 1), right - 2, window.innerWidth - 2), y = Math.min(Math.max(clientY, 1), window.innerHeight - 2);
  for (let into = 0; into <= LOOK_FAR; into += LOOK) {
    const cell = cellAt(grid, x - ways.x * into, y - ways.y * into);
    if (cell) return cell;
  }
  return null;
}

/**
 * The left and right a table rolled across shows its rolling columns in,
 * past its frozen ones; null with the pointer over those, which roll nothing.
 */
export function tableShownAcross(scroller: HTMLElement, { clientX }: Point): readonly [number, number] | null {
  const [left, right] = tableRoom(scroller);
  if (!scroller.matches("[data-table-scroll]")) return [left, right];
  const frozen = scroller.querySelector<HTMLElement>('[data-frozen-edge="true"]')?.getBoundingClientRect();
  if (!frozen) return [left, right];
  if (getComputedStyle(scroller).direction === "rtl") return clientX > frozen.left ? null : [left, frozen.left];
  return clientX < frozen.right ? null : [frozen.right, right];
}
