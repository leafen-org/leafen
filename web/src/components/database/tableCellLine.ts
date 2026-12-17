/**
 * Where a table cell stands among the table's shown rows, read from its row:
 * a row only moved by a row coming or going above it isn't drawn again, and
 * the table writes its place on the row alone (TableGrid, writeRowPlaces).
 * Written on each cell too, a row made at the top of a 30-row table rewrote
 * some 900 cells in the press that made it, each a change the page's editor
 * looked through. The table's head is its first line, its rows from 2 on.
 */
export function cellLine(cell: HTMLElement): number {
  const line = cell.parentElement?.getAttribute("aria-rowindex");
  return line ? Number(line) - 2 : Number.NaN;
}

/** The cell of a column on a shown line of the table, as cellLine reads it. */
export function cellOnLine(grid: ParentNode | null | undefined, line: number, column: string | number | undefined): HTMLElement | null {
  if (!grid || !Number.isFinite(line) || column === undefined) return null;
  return grid.querySelector<HTMLElement>(`[role="row"][aria-rowindex="${line + 2}"] > [data-table-cell][data-col-index="${column}"]`);
}

/** The cell of a column on the line named `line` (viewGroupLines.ts), wherever it stands now; none while its row isn't drawn. */
export function cellOnNamedLine(grid: ParentNode | null | undefined, line: string | undefined, column: string | number): HTMLElement | null {
  if (!grid || line === undefined) return null;
  return grid.querySelector<HTMLElement>(`[role="row"][data-table-line="${CSS.escape(line)}"] > [data-table-cell][data-col-index="${column}"]`);
}

/** The name of the line a cell stands on (viewGroupLines.ts), a table's or a timeline's table's. */
export function cellLineName(cell: HTMLElement): string | undefined {
  const row = cell.parentElement;
  return row?.dataset.tableLine ?? row?.dataset.timelineTableLine;
}

/** Where a cell's row stands among its table's lines by name; -1 for none of them. */
export function cellRow(cell: HTMLElement, lines: readonly string[]): number {
  const line = cellLineName(cell);
  return line === undefined ? -1 : lines.indexOf(line);
}
