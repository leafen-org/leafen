import type { RefObject } from "react";
import type { GraphProperty, GraphRow, GraphRowValue } from "@/contentGraph";
import { useSameItems } from "@/lib/useSameItems";
import { useLinesMoved } from "./linesMoved";
import { rowValuesLocked, rowValuesReadOnly } from "./rowValuesLocked";
import { cellClears, cellFills } from "./tableCellKeys";
import type { TableProjectedRow } from "./tableGridLines";
import type { TablePart } from "./tableInteractionModel";
import type { TableTreeRow } from "./tableViewModel";
import { useCellChosenAfterPressAway } from "./useCellChosenAfterPressAway";
import { useChosenCellOutlivesRow } from "./useChosenCellOutlivesRow";
import { useTableCellRange } from "./useTableCellRange";

/**
 * What is chosen in a table — its chosen cell and its range of cells — and
 * what acts on them, each by its rows' lines (viewGroupLines.ts) and its
 * columns' properties: a value cleared, copied or pulled down its column goes
 * to the rows chosen, whatever rows came in over them since (linesMoved.ts).
 */
export function useTableGridChoice({ gridRef, lines, items, properties, part, readOnly, focusCell, keepDrawn, onSelectAll, onCellsValue, onCopyCells }: {
  gridRef: RefObject<HTMLElement | null>;
  /** The table's rows shown, and their lines' names. */
  lines: readonly string[];
  items: readonly TableTreeRow<TableProjectedRow>[];
  properties: readonly GraphProperty[];
  part(line: number): TablePart;
  readOnly: boolean;
  focusCell(row: number, column: number): void;
  /** Keeps a line drawn in a long table, which draws the rows near the view alone. */
  keepDrawn(line: string): void;
  onSelectAll?(rowIds: readonly string[]): void;
  onCellsValue?(changes: readonly { row: GraphRow; property: GraphProperty; value: GraphRowValue | null }[]): void;
  onCopyCells?(rows: readonly GraphRow[], properties: readonly GraphProperty[]): void;
}) {
  // Escape on chosen cells chooses their rows alone and lets the cells go;
  // the table's keys then act on the rows.
  const chooseRows = (rowIds: readonly string[]) => {
    onSelectAll?.(rowIds);
    const active = document.activeElement;
    if (active instanceof HTMLElement && active.matches("[data-table-cell]")) active.blur();
  };
  // A value a range clears or a pulled value fills: one its reader may change.
  const writable = (row: GraphRow, property: GraphProperty, types: (type: string) => boolean) => !rowValuesReadOnly(readOnly, row, property.type) && types(property.type)
    && !rowValuesLocked(row) && !row.readOnlyValues?.includes(property.id) && !row.hiddenValues?.includes(property.id);
  const rowsOn = (rows: readonly number[]) => rows.flatMap((row) => items[row]?.row.row ?? []);
  const columns = useSameItems(properties.map((property) => property.id));
  // Read before the chosen cell and the range, which go by it.
  const moved = useLinesMoved(lines);
  useChosenCellOutlivesRow(gridRef, lines, focusCell, moved, keepDrawn);
  useCellChosenAfterPressAway(gridRef);
  const cellRange = useTableCellRange({
    gridRef, part, lines, columns, moved, focusCell,
    onRows: (rows) => chooseRows(rows.map((row) => lines[row])),
    onCopy: ({ rows, left, right }) => onCopyCells?.(rowsOn(rows), properties.slice(left, right + 1)),
    onClear: ({ rows, left, right }) => onCellsValue?.(rowsOn(rows).flatMap((row) => properties.slice(left, right + 1)
      .filter((property) => writable(row, property, cellClears)).map((property) => ({ row, property, value: null })))),
    onFill: (from, rows) => {
      const property = properties[from.column], source = items[from.row]?.row.row;
      if (!property || !source) return;
      const value = source.values[property.id] ?? null;
      onCellsValue?.(rowsOn(rows).flatMap((row) => writable(row, property, cellFills) ? [{ row, property, value }] : []));
    },
  });
  return { cellRange, chooseRows };
}
