import { lineGroup } from "./viewGroupLines";

/**
 * A table counting its rows under them — a calculation in its foot, or under
 * each group's rows — carries the choice of a cell whose editor or picker
 * closes along with that cell's row: a value that moves the row within its
 * group (a sort) leaves the choice on the row's cell wherever the row now
 * stands, on the line under it after Enter. A table counting nothing keeps
 * that choice on the line the cell stood on (useChosenCellOutlivesRow), and
 * so does a value sending the row to another group. A value cleared on the
 * chosen cell and a step back (⌘Z) keep the line in both.
 */

// How long after its editor closed a move of the row still carries the choice: a value's row moves a frame or two later.
const CARRIED_MS = 1000;

export type CarriedChoice = { line: string; column: string; below: boolean; until: number };

const carried = new WeakMap<Element, CarriedChoice>();

/** Whether the table `grid` counts its rows under them, which carries a closing editor's choice with its row. */
export function tableCarriesChoice(grid: Element | null | undefined): boolean {
  return Boolean(grid?.querySelector('[data-table-summary-row] [data-table-calculation], [data-group-sums="true"]'));
}

/**
 * Notes that the choice goes with `cell`'s row as its editor or picker
 * closes (`below`: on the line under the row), where its table carries it;
 * `keep` leaves one noted for the same cell as it was (Enter's, ahead of the
 * picker giving its focus back). Whether the table carries it.
 */
export function carryChoiceWithRow(cell: HTMLElement, below: boolean, keep = false): boolean {
  const grid = cell.closest('[role="grid"]');
  const line = cell.closest("[data-table-line]")?.getAttribute("data-table-line");
  const column = cell.dataset.colIndex;
  if (!grid || !line || column === undefined || !tableCarriesChoice(grid)) return false;
  const was = carriedChoiceOf(grid);
  if (keep && was?.line === line && was.column === column) return true;
  carried.set(grid, { line, column, below, until: performance.now() + CARRIED_MS });
  return true;
}

/** The choice the table `grid` carries with a row now, if any. */
export function carriedChoiceOf(grid: Element): CarriedChoice | null {
  const carry = carried.get(grid);
  if (carry && carry.until >= performance.now()) return carry;
  carried.delete(grid);
  return null;
}

/** A press, or a key that moves on, is the person's own choice: the row carries it no more. */
export function dropCarriedChoice(grid: Element) {
  carried.delete(grid);
}

/**
 * The line among `lines` (useChosenCellOutlivesRow) the carried choice stands
 * on now: its row's line in the same group, or the one under it there; -1
 * where the row is no longer shown there — a value that sends it to another
 * group, or out of the view, leaves the choice on its line.
 */
export function carriedLine(carry: CarriedChoice, lines: readonly string[]): number {
  const at = lines.indexOf(carry.line);
  if (at < 0 || !carry.below) return at;
  const next = at + 1;
  return next < lines.length && lineGroup(lines[next]) === lineGroup(lines[at]) ? next : at;
}
