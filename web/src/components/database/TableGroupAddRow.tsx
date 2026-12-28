import { forwardRef, type MouseEvent, type ReactNode } from "react";
import { Plus } from "../icons";
import styles from "./databaseSheet";
import { DatabaseNoResults } from "./DatabaseNoResults";

/** How an empty group of a table a search or filter narrows leads out: its search cleared, or its filters. */
export type EmptyGroupWays = { onEditFilters?(trigger: HTMLElement): void; onClearSearch?(): void };

/**
 * A grouped table's "New page" under one group, which makes a row in it, or
 * its "+ 신규 그룹" under the last group (`groupAdd`, ViewGroupAdd). A group
 * a search or filter leaves empty (`empty`) shows the view's no-results
 * actions in its place — "검색 초기화" while searched, else "필터 편집하기",
 * then "+ 새 페이지" — in a 72px box; one with no rows of its own and no
 * search or filter keeps its "+ 새 페이지".
 */
export const TableGroupAddRow = forwardRef<HTMLDivElement, {
  index: number;
  /** "subitemAdd" is an open row's "+ 새 하위 항목", indented under it. */
  kind: "add" | "newGroup" | "subitemAdd";
  label: string;
  indent?: number;
  /** "+ 신규 그룹" (ViewGroupAdd), given the class that places it. */
  groupAdd?(className: string): ReactNode;
  onAdd(): void;
  /** An empty group's ways out, where a search or filter narrows the table. */
  empty?: EmptyGroupWays;
  /** A row dragged would land in the empty group: its box is tinted. */
  landing?: boolean;
  /** A group of a database gone to the trash: nowhere to add, its filters still. */
  filtersOnly?: boolean;
}>(function TableGroupAddRow({ index, kind, label, indent, groupAdd, onAdd, empty, landing, filtersOnly }, ref) {
  if (kind === "add" && (empty?.onClearSearch || empty?.onEditFilters)) {
    return (
      <div ref={ref} data-index={index} className={styles.tableGroupNoResults} role="row" data-table-group-no-results="" data-group-drop={landing ? "into" : undefined}>
        <div className={styles.tableNoResults} role="gridcell">
          <DatabaseNoResults searching={Boolean(empty.onClearSearch)} onClearSearch={empty.onClearSearch} onEditFilters={empty.onEditFilters}
            onAddRow={filtersOnly ? undefined : onAdd} />
        </div>
      </div>
    );
  }
  return (
    <div ref={ref} data-index={index} className={styles.newRowRail} role="row"
      data-table-group-new-row={kind === "add" ? "true" : undefined} data-table-new-group={kind === "newGroup" ? "true" : undefined}
      data-table-new-subitem={kind === "subitemAdd" ? "true" : undefined}
      style={{ gridTemplateColumns: "var(--table-gutter-width) minmax(0, 1fr)" }}>
      <div className={styles.newRowGutterCell} role="gridcell" aria-hidden="true" />
      <div className={styles.newRowCell} role="gridcell">
        {filtersOnly ? null : kind === "newGroup" ? groupAdd?.(styles.tableNewGroup) : <button type="button" className={styles.newRow} data-types-next=""
          style={indent ? { marginInlineStart: indent } : undefined} onMouseDown={keepFocusAtPress} onClick={() => onAdd()}>
          <Plus size="small" aria-hidden="true" /> {label}</button>}
      </div>
    </div>
  );
});

/**
 * A mouse press on "+ 새 페이지" leaves the focus where it was: the press
 * then gives it to the field that holds what is typed for the new title
 * (TableView), with no move to the button first, which made two focus moves
 * of the one press.
 */
export function keepFocusAtPress(event: MouseEvent<HTMLElement>) {
  if (event.button === 0) event.preventDefault();
}

/** The names of a grouping property's options, which a new group may not take. */
export function groupOptionNames(property: { config?: unknown } | null | undefined): string[] {
  const options = (property?.config as { options?: unknown } | undefined)?.options;
  return Array.isArray(options)
    ? options.map((option) => (option as { name?: unknown })?.name).filter((name): name is string => typeof name === "string")
    : [];
}
