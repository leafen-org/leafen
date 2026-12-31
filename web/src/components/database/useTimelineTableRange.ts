import { useLayoutEffect, useRef, type ClipboardEvent, type RefObject } from "react";
import type { GraphProperty, GraphRow, GraphRowValue } from "@/contentGraph";
import type { TimelineViewOperationContext, TimelineViewOperations, TimelineViewSnapshot } from "./TimelineView";
import type { TimelineTableLane } from "./timelineLaneProjection";
import { useTableCellRange } from "./useTableCellRange";
import { notWrittenSince, useWaitingPastesWritten, writeKnowingNames } from "./pasteNamesAsked";
import { pasteOnTableCell, type TablePaste } from "./tableCellPaste";
import { copyTableCells, pastedLines } from "./tablePasteWrite";
import { filledCells } from "./tableCellFill";
import { cellOnLine } from "./tableCellLine";
import { cellClears, chooseCellByKey } from "./tableCellKeys";
import { showRangeEnd } from "./tableCellReveal";
import { useLinesMoved } from "./linesMoved";
import { useRowsOrCells } from "./rowsOrCells";
import { useSameItems } from "@/lib/useSameItems";
import { rowValuesLocked } from "./rowValuesLocked";
import type { TablePart } from "./tableInteractionModel";

/** What a timeline's table's range does with its rows' values, by their ids and its columns' properties'. */
export type TimelineTableCells = {
  copy(rowIds: readonly string[], propertyIds: readonly string[]): void;
  clear(rowIds: readonly string[], propertyIds: readonly string[]): void;
  /** Gives its first row's values to the rows under it, or its first column's to the columns beside it. */
  fill?(rowIds: readonly string[], propertyIds: readonly string[], way: "down" | "right"): void;
  /** Writes a paste from the rows given on, its lines past them made new rows after its `after` line. */
  paste?(rowIds: readonly string[], propertyIds: readonly string[], paste: TablePaste): void;
};

type Run = <Result>(requestKey: string, perform: (context: TimelineViewOperationContext) => Promise<Result>,
  publish?: (result: Result, context: TimelineViewOperationContext) => void, write?: boolean) => Promise<void>;

interface TimelineTableCellsInput {
  snapshot: Pick<TimelineViewSnapshot, "rows" | "properties" | "dataSource" | "propertyValueContext" | "propertyCellEnvironment">;
  readOnly: boolean;
  operations: Pick<TimelineViewOperations, "moveOrResizeRow">;
  run: Run;
  /** Writes the rows a paste fills and makes rows of its lines past the table's part, after a line, one step (useTimelineRowsMade). */
  makeRows?(changed: readonly GraphRow[], lines: readonly GraphRow["values"][], after: string): void;
}

/**
 * A timeline's table's cells as its range copies, clears, fills and pastes them, a
 * table's way (TableView): values written to all the rows at once, one step
 * of ⌘Z (moveOrResizeRow with the other rows alongside); a locked row, a
 * value Leafen works out and a table that only shows its values keep theirs.
 */
export function useTimelineTableCells(input: TimelineTableCellsInput): TimelineTableCells {
  const latest = useRef(input);
  latest.current = input;
  useWaitingPastesWritten();
  return timelineTableCells(input, () => latest.current);
}

/** `latest` gives the table as it is by the time a paste or a fill that asked who it names is written (pasteNamesAsked.ts). */
function timelineTableCells({ snapshot, readOnly }: TimelineTableCellsInput, latest: () => TimelineTableCellsInput): TimelineTableCells {
  const rowsNow = () => new Map(latest().snapshot.rows.map((row) => [row.id, row]));
  const rowsOf = (ids: readonly string[]) => ids.flatMap((id) => snapshot.rows.find((row) => row.id === id) ?? []);
  const propertiesOf = (ids: readonly string[]) => ids.flatMap((id) => snapshot.properties.find((property) => property.id === id) ?? []);
  const write = (values: Map<string, Record<string, unknown>>) => {
    const { operations, run } = latest(), [first, ...rest] = [...values.keys()];
    if (first) void run(`row:cells:${first}`, (context) => operations.moveOrResizeRow(first, values.get(first)!, context,
      Object.fromEntries(rest.map((id) => [id, values.get(id)!]))), undefined, true);
  };
  // A value as the write takes it: alone, or with its words' formatting.
  const given = (value: GraphRowValue | null) => value?.spans?.length ? value : value?.value ?? null;
  const writable = (row: GraphRow, property: GraphProperty) => !rowValuesLocked(row) && !row.readOnlyValues?.includes(property.id) && !row.hiddenValues?.includes(property.id);
  return {
    copy: (rowIds, propertyIds) => copyTableCells(snapshot.dataSource.id, rowsOf(rowIds), propertiesOf(propertyIds), snapshot.propertyValueContext),
    clear: (rowIds, propertyIds) => {
      if (readOnly) return;
      const columns = propertiesOf(propertyIds).filter((property) => cellClears(property.type));
      write(new Map(rowsOf(rowIds).map((row) => [row.id, Object.fromEntries(columns.filter((property) => writable(row, property)).map((property) => [property.id, null]))])));
    },
    fill: readOnly ? undefined : (rowIds, propertyIds, way) => {
      const filled = rowsOf(rowIds), properties = propertiesOf(propertyIds);
      writeKnowingNames(snapshot.propertyCellEnvironment, (names) => filledCells({ rows: filled, properties, way,
        writable, databaseId: snapshot.dataSource.id, context: latest().snapshot.propertyValueContext, names }), (cells) => {
        const values = new Map<string, Record<string, unknown>>(), now = rowsNow();
        for (const { row, property, value } of cells) {
          const kept = notWrittenSince(row, now.get(row.id) ?? row, { [property.id]: value ?? { type: property.type, value: null } });
          for (const [id, cell] of Object.entries(kept)) values.set(row.id, { ...values.get(row.id), [id]: given(cell) });
        }
        write(values);
      });
    },
    paste: readOnly ? undefined : (rowIds, propertyIds, paste) => {
      const targets = rowsOf(rowIds), properties = propertiesOf(propertyIds);
      writeKnowingNames(snapshot.propertyCellEnvironment, (names) => pastedLines(paste, properties, latest().snapshot.propertyValueContext.pagesById, names), (lines) => {
        const { makeRows } = latest(), now = rowsNow(), rows = targets.map((row) => now.get(row.id) ?? row);
        const kept = rows.map((row, at) => Object.fromEntries(Object.entries(notWrittenSince(targets[at], row, lines[at] ?? {}))
          .filter(([id]) => writable(row, properties.find((property) => property.id === id)!))));
        if (lines.length > rows.length && paste.after && makeRows) {
          makeRows(rows.map((row, at) => ({ ...row, values: { ...row.values, ...kept[at] } })), lines.slice(rows.length), paste.after);
          return;
        }
        write(new Map(rows.flatMap((row, at) => Object.keys(kept[at]).length
          ? [[row.id, Object.fromEntries(Object.entries(kept[at]).map(([id, value]) => [id, given(value)]))] as const] : [])));
      });
    },
  };
}

/**
 * A timeline's table's range of cells, the table's own piece
 * (useTableCellRange): Shift and the arrows grow it from the chosen cell within
 * its group, Escape chooses its rows, Delete and Backspace clear it, ⌘C copies
 * it, ⌘X copies and clears it, ⌘D and ⌘R fill it from its first row and column,
 * a paste fills it, a letter writes the chosen cell. The timeline table's chosen cell has no corner dot.
 * Its cells take the range's tint themselves (`data-cell-range`), its rows not
 * drawn again for it.
 */
export function useTimelineTableRange({ rowsRef, part, items, propertyIds, cells, chosenRows, chooseLines }: {
  rowsRef: RefObject<HTMLElement | null>;
  part(line: number): TablePart;
  /** Its rows in their lines' order. */
  items: readonly TimelineTableLane[];
  propertyIds: readonly string[];
  cells?: TimelineTableCells;
  /** The rows chosen, which let its cells go (rowsOrCells.ts). */
  chosenRows?: ReadonlySet<string>;
  /** Chooses the rows of the lines given, as its rows' choice. */
  chooseLines(lines: readonly string[]): void;
}) {
  const lines = useSameItems(items.map((item) => item.line ?? item.row.id)), moved = useLinesMoved(lines);
  const rowIds = (rows: readonly number[]) => rows.map((row) => items[row].row.id);
  const range = useTableCellRange({
    gridRef: rowsRef, part, lines, columns: propertyIds, moved,
    focusCell: (row, column) => { const cell = cellOnLine(rowsRef.current, row, column); if (cell) chooseCellByKey(cell); },
    showEnd: (end, from) => { const cell = cellOnLine(rowsRef.current, end.row, end.column); if (cell) showRangeEnd(cell, from.column); },
    // Its rows chosen, the cell lets the focus go, as a chosen cell's Escape does (TimelineTableCell).
    onRows: (rows) => {
      const active = document.activeElement;
      if (active instanceof HTMLElement && active.matches("[data-table-cell]")) active.blur();
      chooseLines(rows.map((row) => lines[row]));
    },
    onClear: ({ rows, left, right }) => cells?.clear(rowIds(rows), propertyIds.slice(left, right + 1)),
    onCopy: ({ rows, left, right }) => cells?.copy(rowIds(rows), propertyIds.slice(left, right + 1)),
    onFill: () => {},
    onFillCells: cells?.fill && (({ rows, left, right }, way) => cells.fill!(rowIds(rows), propertyIds.slice(left, right + 1), way)),
  });
  useRowsOrCells({ gridRef: rowsRef, chosenRows, letCellsGo: range.clear, letRowsGo: () => chooseLines([]), chooseCells: range.ofLines });
  const { cells: covered } = range;
  useLayoutEffect(() => {
    const grid = rowsRef.current;
    if (!grid) return;
    for (const cell of grid.querySelectorAll<HTMLElement>("[data-cell-range]")) delete cell.dataset.cellRange;
    if (!covered) return;
    for (const line of covered.rows) {
      for (let column = covered.left; column <= covered.right; column += 1) {
        const cell = cellOnLine(grid, line, column);
        if (cell) cell.dataset.cellRange = "true";
      }
    }
  }, [covered, rowsRef, items]);
  return {
    keyDown: range.keyDown,
    chosen: range.chosen,
    clear: range.clear,
    paste: (event: ClipboardEvent<HTMLElement>) => pasteOnTableCell(event, { range, part, lines, row: (line) => items[line].row.id,
      write: cells?.paste ? (ids, column, paste) => cells.paste!(ids, propertyIds.slice(column), paste) : undefined }),
  };
}
