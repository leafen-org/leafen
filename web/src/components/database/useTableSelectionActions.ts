import { useRef, type RefObject } from "react";
import type { GraphProperty, GraphRow } from "@/contentGraph";
import { copyTextWithMime, LEAFEN_BLOCKS_MIME, LEAFEN_TABLE_ROWS_MIME } from "@/lib/clipboard";
import { absolutePageUrl } from "@/lib/navigation";
import type { usePageNames } from "@/lib/pageNames";
import { inlineStartX } from "@/lib/readingDirection";
import type { TitleValue } from "@/lib/titleMerge";
import type { TextSpan } from "@/lib/types";
import type { useCommittedOperationScope } from "../product/useCommittedOperationScope";
import { nativeBoardQueryBounds } from "./boardViewModel";
import { graphViewFilterSeeds } from "./graphViewFilterSeeds";
import { doRowMenuLineByKey, openRowMenuByKey, type RowMenuLine } from "./rowMenuByKey";
import { notWrittenSince, useWaitingPastesWritten, writeKnowingNames } from "./pasteNamesAsked";
import { rowPagesClipboard } from "./rowPagesClipboard";
import { rowValuesLocked } from "./rowValuesLocked";
import type { TablePaste } from "./tableCellPaste";
import { TABLE_CLIPBOARD_BOUNDS, tableClipboardEntry } from "./tableClipboardModel";
import { tableRowPage } from "./TableGrid";
import { useChosenRowsAnswered, type ChosenRows } from "./chosenRowsMenu";
import { useChosenRowsPlace } from "./chosenRowsPlace";
import { selectedRowMutation, selectedRowsWithValue } from "./tableInteractionModel";
import { copyTableCells, pastedLines, pastedRowsMade, tableCellsClipboard } from "./tablePasteWrite";
import type { TableViewOperationContext, TableViewOperations, TableViewSnapshot } from "./TableView";
import type { groupedLinesAsNow } from "./tableViewModel";
import type { useTableRowChoice } from "./useTableRowChoice";
import { chosenRowsOf, groupLine, rowsPerLine } from "./viewGroupLines";
import { copiesPlace } from "./viewRowOrder";

/** What a table's actions on its chosen rows read from the table. */
export interface TableSelectionActionsInput {
  snapshot: TableViewSnapshot;
  operations: TableViewOperations;
  readOnly: boolean;
  rootRef: RefObject<HTMLDivElement | null>;
  pageNames: ReturnType<typeof usePageNames>;
  properties: readonly GraphProperty[];
  allRows: GraphRow[];
  projection: ReturnType<typeof groupedLinesAsNow>;
  groupProperty: GraphProperty | undefined;
  selectedRows: ReadonlySet<string>;
  selectedList: readonly GraphRow[];
  chooseRows: ReturnType<typeof useTableRowChoice>;
  focusLifecycle: ReturnType<typeof useCommittedOperationScope>;
  mutate<Result>(requestKey: string, perform: (context: TableViewOperationContext) => Promise<Result>): Promise<unknown>;
  updateViewConfig(patch: Record<string, unknown>, requestKey: string, step?: boolean): void;
}

/**
 * A table's actions on its chosen rows: copying them and their cells,
 * moving them to the trash, duplicating them, setting a value on all of
 * them, their menu by key, and a paste into the table.
 */
export function useTableSelectionActions({
  snapshot, operations, readOnly, rootRef, pageNames, properties, allRows, projection, groupProperty, selectedRows, selectedList,
  chooseRows, focusLifecycle, mutate, updateViewConfig,
}: TableSelectionActionsInput) {
  // Selected rows go to other apps as their pages, and to a page in Leafen as copies of them (rowPagesClipboard.ts), cut ones as
  // leaving their database for it; a paste in a table still takes the rows' values.
  function copySelected(cut = false) {
    const rows = selectedList;
    if (!rows.length) return;
    const copied = rowPagesClipboard(rows.map((row) => ({ id: row.id, href: absolutePageUrl(row.id),
      title: pageNames.title(tableRowPage(row, snapshot.properties, snapshot.workspaceId)) })), cut);
    const payload = tableRowsClipboard(rows, properties);
    void copyTextWithMime(copied.text, LEAFEN_TABLE_ROWS_MIME, tableClipboardEntry(payload),
      { "text/html": copied.html, [LEAFEN_BLOCKS_MIME]: copied.blocks }, TABLE_CLIPBOARD_BOUNDS);
  }
  // Other apps read the cells as shown; a paste in Leafen keeps formatting and, in the same column, the value itself (tablePasteWrite.ts).
  const copyCells = (rows: readonly GraphRow[], shown: readonly GraphProperty[]) => copyTableCells(snapshot.dataSource.id, rows, shown, snapshot.propertyValueContext);
  const tableRowsClipboard = (rows: readonly GraphRow[], shown: readonly GraphProperty[]) => tableCellsClipboard(snapshot.dataSource.id, rows, shown, snapshot.propertyValueContext);
  // Selected rows go to the trash with their sub-items, a sub-item whose row goes too not sent again; one pressed
  // while another is out goes too, as every write does (mutate; the bar's trash waits on no save).
  function deleteSelected() {
    const byId = new Map(allRows.map((row) => [row.id, row])), chosen = chosenRowsOf(selectedRows);
    const underSelected = (row: GraphRow) => {
      for (let parent = row.subitemParentId; parent; parent = byId.get(parent)?.subitemParentId ?? null) {
        if (chosen.has(parent)) return true;
      }
      return false;
    };
    const mutation = selectedRowMutation(selectedList.filter((row) => !underSelected(row)).map((row) => row.id), "delete");
    void mutate("rows:delete", (context) => operations.deleteRows(mutation.rowIds, context));
  }
  // The copies go after the last row shown, in the order their rows show, those the filter hides copied too, and the shown ones'
  // are selected in place of their rows (copiesPlace); a copy for each chosen line, placed by the last.
  function duplicateSelected() { duplicateRowsSelectingCopies([...selectedRows], [...selectedRows]); }
  function copiesAt(chosen: readonly string[]) {
    const parents = new Map(projection.rows.map(({ row }) => [row.id, row.parentId ?? null]));
    return copiesPlace(projection.groups.map((group) => group.rows.map(({ row }) => groupLine(groupProperty ? group.key : undefined, row.id))), chosen,
      allRows.map(({ id }) => id), (left, right) => parents.get(left) === parents.get(right));
  }
  useChosenRowsPlace(selectedRows, copiesAt);
  function duplicateRowsSelectingCopies(chosen: readonly string[], lines?: readonly string[]) {
    const { rowIds: copied, place, shownCount } = copiesAt(chosen);
    const scope = focusLifecycle.signal;
    void mutate("rows:duplicate", async (context) => {
      const copies = await operations.duplicateRows(copied, context, place);
      if (copies?.length && !scope.aborted) chooseRows(copies.slice(0, shownCount), lines);
    });
  }
  // A value set from the selection bar goes to every selected row it may; one row's alone goes over what it was typed on.
  function setSelectedValue(property: GraphProperty, value: unknown, spans?: TextSpan[], typed?: boolean, typedOn?: TitleValue | null) {
    const changes = selectedRowsWithValue(selectedList, property, value, spans);
    const on = selectedList.length === 1 ? typedOn : null;
    if (changes.length) void mutate(`rows:selected:${property.id}`, (context) => operations.commitRows(changes, context, typed || Boolean(on), on));
  }
  // What a menu of them all takes: from their bar's "⋯", by ⌘/, or a right press on one of them.
  const selectedRowsMenu = () => ({ rowIds: selectedList.map((line) => line.id),
    titles: rowsPerLine(selectedList, selectedRows).map((line) => tableRowPage(line, snapshot.properties, snapshot.workspaceId).title),
    onDuplicate: duplicateSelected, onTrash: deleteSelected, onValue: setSelectedValue }) satisfies ChosenRows;
  useChosenRowsAnswered(rootRef, () => readOnly || selectedRows.size < 2 ? null : selectedRowsMenu());
  const firstSelectedRow = () => [...rootRef.current?.querySelectorAll<HTMLElement>("[data-table-row-id]") ?? []]
    .find((row) => selectedRows.has(row.dataset.tableLine ?? ""));
  function openSelectedMenuByKey() {
    const more = rootRef.current?.querySelector<HTMLElement>("[data-table-selection-more]");
    const first = firstSelectedRow();
    // One row: its page item menu (rowMenuByKey.ts); one row on two lines is two.
    if (selectedRows.size === 1 && first) { openRowMenuByKey(() => operations.openRowContextMenuFromElement(selectedList[0].id, first, duplicateSelected)); return; }
    if (selectedRows.size < 2 || !first || !operations.openRowsContextMenuAt) { more?.click(); return; }
    const row = first.getBoundingClientRect();
    const cell = first.querySelector<HTMLElement>("[data-table-cell]")?.getBoundingClientRect() ?? row;
    operations.openRowsContextMenuAt({ ...selectedRowsMenu(), byKey: true }, { x: inlineStartX(cell, -8, first), y: row.bottom, top: row.top }, first);
  }
  // One line of that menu, by its key with the menu shut (rowMenuLineKey): of the first chosen row, drawn or, to open it alone, not.
  function doSelectedMenuLine(line: RowMenuLine) {
    const first = firstSelectedRow() ?? (line === "new_tab" || line === "open" ? rootRef.current : null);
    if (first) doRowMenuLineByKey(line, () => operations.openRowContextMenuFromElement(selectedList[0].id, first));
  }
  // A paste's rows take its values in one step, a locked row keeping its own; its lines past them are new rows in the same step (tablePasteWrite.ts).
  function writePaste(targetRows: readonly GraphRow[], pasted: TablePaste, lines: readonly GraphRow["values"][]) {
    if (readOnly) return;
    const now = new Map(allRows.map((row) => [row.id, row]));
    const changes = targetRows.flatMap((target, offset) => {
      const row = now.get(target.id) ?? target, values = notWrittenSince(target, row, lines[offset] ?? {});
      return rowValuesLocked(row) || !Object.keys(values).length ? [] : [{ ...row, values: { ...row.values, ...values } }];
    });
    const rows = lines.length > targetRows.length && pasted.after && operations.pasteRows ? pastedRowsMade({ view: snapshot.view, groupProperty,
      filterSeeds: (omit) =>
        graphViewFilterSeeds(snapshot.properties, snapshot.view,
          { currentUserId: snapshot.currentUserId, currentPageId: snapshot.contextPageId, omitPropertyIds: omit },
          nativeBoardQueryBounds),
      row: (id) => now.get(id), shownIds: () => allRows.map(({ id }) => id) }, lines.slice(targetRows.length), pasted.after) : null;
    if (rows) void mutate(`row-paste:${snapshot.dataSource.id}`, async (context) => {
      // Placed in the drawing they show in: placed at the server's answer, they stood last to first until then.
      await operations.pasteRows!(changes, rows.made, context, (ids) => {
        const order = rows.order(ids);
        if (order) updateViewConfig({ rowOrder: order }, `row-order:${snapshot.view.id}`, false);
      });
    });
    else if (changes.length) void mutate(`row-paste:${snapshot.dataSource.id}`, (context) => operations.commitRows(changes, context));
  }
  useWaitingPastesWritten();
  // One that asks who it names first is written on the rows as they are by then (pasteNamesAsked.ts).
  const latest = useRef({ snapshot, writePaste });
  latest.current = { snapshot, writePaste };
  function paste(targetRows: readonly GraphRow[], columns: readonly GraphProperty[], pasted: TablePaste) {
    if (readOnly) return;
    writeKnowingNames(snapshot.propertyCellEnvironment,
      (names) => pastedLines(pasted, columns, latest.current.snapshot.propertyValueContext?.pagesById ?? {}, names),
      (lines) => latest.current.writePaste(targetRows, pasted, lines));
  }
  return {
    copySelected, copyCells, deleteSelected, duplicateSelected, duplicateRowsSelectingCopies, setSelectedValue,
    selectedRowsMenu, openSelectedMenuByKey, doSelectedMenuLine, paste,
  };
}
