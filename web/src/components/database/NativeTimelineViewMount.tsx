"use client";

import { useMemo, useRef, useState, type MouseEvent as ReactMouseEvent, type ReactNode } from "react";
import type { GraphDataSource, GraphProperty, GraphRow, GraphView } from "@/contentGraph";
import type { DatabaseSubitemsFeature } from "@/lib/types";
import type { NativeTableProductAdapter } from "@/lib/nativeTableProductAdapter";
import type { NativeTimelineProductAdapter } from "@/lib/nativeTimelineProductAdapter";
import { rowNotYetMade } from "@/lib/rowMadeHere";
import { errorField } from "@/lib/errorField";
import { databaseQueryErrorCodes } from "@/databaseQueryWire.generated";
import type { TimelineRowOpenMode } from "./TimelineRows";
import {
  TimelineView,
  type TimelineDependencyPage,
  type TimelineViewOperationContext,
  type TimelineViewOperations,
  type TimelineViewSnapshot,
} from "./TimelineView";
import { nativeBoardQueryBounds } from "./boardViewModel";
import { useDatabaseOwnPage } from "./databaseFullPageLink";
import { effectiveOpenPageIn } from "./databaseViewShared";
import { firstLoadLimit, groupRowLoads, loadMoreStep, topRowCount } from "./queryProjection";
import { graphRowsIdentity, type DatabaseFilterGraph } from "./databaseFilterSnapshot";
import { useNativePropertyCells } from "./useNativePropertyCells";
import { HeldRowSourceContext, useHeldRowSource } from "./heldRowSource";
import { rowsInViewOrder, viewKeepsOwnRowOrder, viewRowOrderPlacing, type CopiesPlace } from "./viewRowOrder";
import { timelineDependencySettings } from "./timelineDependencySettings";
import { rowsById } from "./presentedPages";
import { moveShownRows, movedRowsValues } from "./viewRowMove";
import { TimelineQueryShownContext } from "./TimelineTableNoResults";
import type { ViewNoResultsCommands } from "./DatabaseNoResults";
import type { ViewRowsTrash } from "./cardSelection";

const NO_ROWS: ReadonlySet<string> = new Set();

/**
 * The links the rows shown (`of` them) name in their own Blocked by
 * (`predecessorPropertyId`), as this device has them: drawn until a read
 * gives the server's, with no ID of their own (timelineDependencyEdits).
 */
function linksNamedHere(rows: readonly GraphRow[], predecessorPropertyId: string, shown: ReadonlySet<string>, of: (rowId: string) => boolean = () => true) {
  return rows.filter((row) => shown.has(row.id) && of(row.id)).flatMap((row) => {
    const value = row.values[predecessorPropertyId]?.value;
    return (Array.isArray(value) ? value : []).filter((id): id is string => typeof id === "string" && id !== row.id && shown.has(id))
      .map((predecessorRowId) => ({ id: "", predecessorRowId, successorRowId: row.id }));
  });
}

/** A link read refused for a row shown that the server doesn't have now (LEAFEN_DATABASE_DEPENDENCY_NOT_FOUND). */
const rowNotThere = (error: unknown) => errorField(error, "code") === databaseQueryErrorCodes.dependencyNotFound;

type NativeTimelineViewMountProps = {
  adapter?: NativeTimelineProductAdapter;
  /** Saves cells edited in the table panel, as a table saves its cells. */
  cellAdapter?: NativeTableProductAdapter;
  currentUserId?: string;
  dataSource: GraphDataSource;
  dataSources: readonly GraphDataSource[];
  filterGraph: DatabaseFilterGraph;
  onError(error?: unknown): void;
  onOpenRow(rowId: string, mode: TimelineRowOpenMode): void;
  /** Closes the row open in the side peek, by a table row's "닫기". */
  onCloseRow?(): void;
  /** A group menu's "그룹 편집": the view's group settings. */
  onOpenGroupSettings?(trigger: HTMLElement): void;
  /** A group menu's "휴지통으로 이동" for the group's rows. */
  trashRows?: ViewRowsTrash;
  /** ⌘D on chosen bars: copies them and gives back their copies. */
  duplicateRows?(rowIds: readonly string[], place?: CopiesPlace): Promise<readonly string[] | void>;
  openRowContextMenu(rowId: string, event: ReactMouseEvent<HTMLElement>, duplicate?: () => void): void;
  openRowContextMenuFromElement(rowId: string, element: HTMLElement, duplicate?: () => void): void;
  pageId: string;
  /** The page the view is on, a linked view's own: "current page" in its filters. */
  contextPageId?: string;
  properties: readonly GraphProperty[];
  readOnly: boolean;
  rowContextMenu: ReactNode;
  rows: readonly GraphRow[];
  subitems?: DatabaseSubitemsFeature | null;
  view: GraphView;
  workspaceId: string;
  /** What its table offers when its search or filters leave it no row: its toolbar's search and filters. */
  noResults?: ViewNoResultsCommands;
};

export function NativeTimelineViewMount({
  adapter,
  cellAdapter,
  currentUserId,
  dataSource,
  dataSources,
  filterGraph,
  onError,
  onOpenRow,
  onCloseRow,
  onOpenGroupSettings,
  trashRows,
  duplicateRows,
  openRowContextMenu,
  openRowContextMenuFromElement,
  pageId,
  contextPageId,
  properties,
  readOnly,
  rowContextMenu,
  rows,
  subitems = null,
  view,
  workspaceId,
  noResults,
}: NativeTimelineViewMountProps) {
  const snapshotIdentity = useMemo(
    () => JSON.stringify([dataSource, view, properties]) + graphRowsIdentity(rows),
    [dataSource, properties, rows, view],
  );
  const contextIdentity = `${currentUserId ?? "anonymous"}:${workspaceId}:${pageId}:${dataSource.id}:${view.id}`;
  const generation = useRef({ identity: "", value: 0 });
  if (generation.current.identity !== snapshotIdentity) {
    generation.current = { identity: snapshotIdentity, value: generation.current.value + 1 };
  }
  const { propertyCellEnvironment, propertyValueContext } = useNativePropertyCells({
    // A locked page's timeline keeps its table's cells' ways: they only show their values (cellReadOnly.ts).
    adapter: cellAdapter, readOnly, contextIdentity, currentUserId, dataSource, dataSources, filterGraph,
    pageId, properties, requestGeneration: generation.current.value, rows, workspaceId,
  });
  const dependency = timelineDependencySettings(view, dataSource, properties);
  // An inline timeline shows its first rows, 50 unless its view says, and as many more at each "더 불러오기", a row made
  // here at once; a database's own page shows every row. A grouped one, inline or on its own page, each group's
  // first rows and its own "더 불러오기", a row made here at once (TimelineView's useListGroupLoads).
  const ownPage = useDatabaseOwnPage(), perGroup = properties.some((property) => property.id === view.config.groupBy);
  const loadLimit = perGroup ? groupRowLoads(view, false).first : ownPage ? undefined : firstLoadLimit(view);
  const windowKey = `${view.id}:${perGroup ? "groups" : loadLimit ?? "all"}`;
  const [shownRows, setShownRows] = useState<{ key: string; count: number; made: ReadonlySet<string> }>({ key: "", count: 0, made: new Set() });
  const rowWindow = useMemo(() => loadLimit === undefined ? undefined
    : shownRows.key === windowKey ? { limit: loadLimit, count: shownRows.count, made: shownRows.made, perGroup } : { limit: loadLimit, count: loadLimit, made: NO_ROWS, perGroup },
  [loadLimit, perGroup, shownRows, windowKey]);
  const windowRef = useRef(rowWindow);
  windowRef.current = rowWindow;
  const widen = (change: (current: NonNullable<typeof rowWindow>) => { count: number; made: ReadonlySet<string> }) => {
    const current = windowRef.current;
    if (current) setShownRows({ key: windowKey, ...change(current) });
  };
  // Public presentation draws the relation values it can read; authenticated
  // pages use the bounded edge API and its stale-configuration guard.
  const revision = adapter ? dependency.revision : 0;
  const dependencySnapshotIdentity = `${contextIdentity}:${revision}:${snapshotIdentity}`;
  const snapshot = useMemo<TimelineViewSnapshot>(() => ({
    snapshotIdentity,
    dependencySnapshotIdentity,
    contextIdentity,
    requestGeneration: generation.current.value,
    workspaceId,
    subitemsOn: Boolean(subitems),
    contextPageId: contextPageId ?? pageId,
    currentUserId,
    dataSource,
    view,
    properties,
    rows,
    // Made when it is read: the timeline's bars are made from its rows alone.
    get pagesById() { return rowsById(rows); },
    rowsAreAll: true,
    pagePresentationById: {},
    propertyCellEnvironment,
    propertyValueContext,
    queryBounds: nativeBoardQueryBounds,
    dependencyEdges: [],
    dependencyPropertyId: dependency.propertyId,
    dependencyRevision: revision,
    dependencyNextCursor: null,
    dependencyHasMore: revision > 0,
    rowWindow,
  }), [subitems, rowWindow, contextIdentity, contextPageId, currentUserId, dataSource, dependency.propertyId,
    dependencySnapshotIdentity, pageId, properties, propertyCellEnvironment, propertyValueContext, revision, rows,
    snapshotIdentity, view, workspaceId]);
  const currentSnapshot = useRef(snapshot);
  currentSnapshot.current = snapshot;
  const operations = useMemo<TimelineViewOperations>(() => {
    const isCurrent = (context: TimelineViewOperationContext) => {
      const current = currentSnapshot.current;
      return !context.signal.aborted
        && context.contextIdentity === current.contextIdentity
        && context.snapshotIdentity === current.snapshotIdentity
        && context.dependencySnapshotIdentity === current.dependencySnapshotIdentity
        && context.requestGeneration === current.requestGeneration
        && context.dataSourceId === current.dataSource.id
        && context.viewId === current.view.id;
    };
    return {
      // The rows shown take it in as it shows, with its title's editor (TimelineView): drawn together.
      createDatedRow: async (dayKey, seeds, context, alongside, after, shownIds) => {
        let shown = false;
        const along = (row: GraphRow) => {
          shown = true;
          // Named among the rows made here only where the rows shown would leave it out: the
          // timeline isn't drawn again for it, ahead of its rows.
          const current = windowRef.current;
          if (current && (current.perGroup || topRowCount(currentSnapshot.current.rows) >= current.count)) widen(() => ({ count: current.count, made: new Set([...current.made, row.id]) }));
          // In a view keeping its own order it goes after the lines the timeline shows, in the same drawing,
          // under its other bars by "+ 새로 만들기": with its table shut, the rows of no date it draws no line
          // for are left out of that order and so come after it.
          const now = currentSnapshot.current;
          if (viewKeepsOwnRowOrder(now.view.config)) void adapter?.updateView({ ...now.view, config: { ...now.view.config,
            rowOrder: viewRowOrderPlacing(now.view.config, shownIds ?? rowsInViewOrder(now.rows, now.view.config).map(({ id }) => id), [row.id]) } },
          () => isCurrent(context)).catch(() => undefined);
          alongside?.(row);
        };
        const row = await adapter?.createDatedRow(dataSource, view, dayKey, seeds, () => isCurrent(context), along,
          after && revision > 0 ? { predecessorRowId: after, revision } : undefined) ?? null;
        if (row && !shown) along(row);
        return row;
      },
      createSubitem: async (parentId, values, context) => {
        const row = await cellAdapter?.createRow(dataSource, parentId, null, () => isCurrent(context), values, undefined,
          subitems ? { parentPropertyId: subitems.parentPropertyId, childrenPropertyId: subitems.childrenPropertyId } : undefined) ?? null;
        if (row) widen((current) => ({ count: current.count, made: new Set([...current.made, row.id]) }));
        // In a view keeping its own order it goes after what the view shows, as a table's does.
        if (row && viewKeepsOwnRowOrder(view.config)) {
          void adapter?.updateView({ ...view,
            config: { ...view.config,
              rowOrder: viewRowOrderPlacing(view.config, rowsInViewOrder(rows, view.config).map(({ id }) => id), [row.id]) } },
            () => isCurrent(context)).catch(() =>
            undefined);
        }
        return row;
      },
      // A table row's "+": made as a table's row "+" makes one, by its writer beside the row, among its parent's rows,
      // where the view keeps its own order put beside it there too, in the same drawing (TableView's addRow).
      createRowBeside: cellAdapter && !readOnly ? async (beside, seeds, context, alongside) => {
        const now = currentSnapshot.current, parentId = now.rows.find((row) => row.id === beside.id)?.subitemParentId ?? null;
        const title = now.properties.find((property) => property.dataSourceId === dataSource.id && property.type === "title");
        const values = { ...seeds.properties, ...(title && seeds.title != null ? { [title.id]: seeds.title } : {}) };
        let shown = false;
        const along = (row: GraphRow) => {
          shown = true;
          widen((current) => ({ count: current.count, made: new Set([...current.made, row.id]) }));
          // In a sorted view it asks whether the sort goes, as a table's row "+" does (rowMadeBeside).
          const placed = viewKeepsOwnRowOrder(now.view.config) ? { ...now.view, config: { ...now.view.config,
            rowOrder: viewRowOrderPlacing(now.view.config, rowsInViewOrder(now.rows, now.view.config).map(({ id }) => id), [row.id], beside) } } : null;
          if (placed) void adapter?.updateView(placed, () => isCurrent(context)).catch(() => undefined);
          alongside?.(row, Boolean(placed && !parentId && cellAdapter.rowMadeBeside?.(placed)));
        };
        const row = await cellAdapter.createRow(dataSource, parentId, beside.side === "after" ? beside.id : null, () => isCurrent(context), values,
          beside.side === "before" ? beside.id : undefined, subitems ? { parentPropertyId: subitems.parentPropertyId, childrenPropertyId: subitems.childrenPropertyId } : undefined,
          false, false, along) ?? null;
        if (row && !shown) along(row);
        return row;
      } : undefined,
      // A paste's rows, by its table's writer as a table's (nativeTableProductAdapter pasteRows): made among the parent's rows of
      // the row they go after, and after it where the view keeps its own order, in the same step.
      pasteRows: cellAdapter?.pasteRows && !readOnly ? async (changed, made, context) => {
        const now = currentSnapshot.current, parentId = now.rows.find((row) => row.id === made.after)?.subitemParentId ?? null;
        await cellAdapter.pasteRows!(dataSource, changed, { parentId, afterRowId: made.after, seeds: made.seeds, rows: made.rows }, () => isCurrent(context),
          subitems ? { parentPropertyId: subitems.parentPropertyId, childrenPropertyId: subitems.childrenPropertyId } : undefined, (ids) => {
            widen((current) => ({ count: current.count, made: new Set([...current.made, ...ids]) }));
            if (viewKeepsOwnRowOrder(now.view.config)) void adapter?.updateView({ ...now.view, config: { ...now.view.config, rowOrder: viewRowOrderPlacing(now.view.config,
              rowsInViewOrder(now.rows, now.view.config).map(({ id }) => id), ids, { id: made.after, side: "after" }) } }, () => isCurrent(context)).catch(() => undefined);
          });
      } : undefined,
      discardRow: cellAdapter?.discardRow && !readOnly ? (rowId) => void cellAdapter.discardRow!(rowId) : undefined,
      createDatePropertyAndSelect: (name, context) => adapter?.createDatePropertyAndSelect(dataSource, view, name, () => isCurrent(context)) ?? Promise.resolve(),
      updateView: (next, context, step) => adapter?.updateView(next, () => isCurrent(context), step) ?? Promise.resolve(),
      moveOrResizeRow: (rowId, values, context, alongside) => adapter?.moveOrResizeRow(rowId, values, () => isCurrent(context), alongside) ?? Promise.resolve(),
      // Rows moved in its table or by a bar, as a list's rows move (moveShownRows): among the rows as the timeline shows them,
      // another group's value in the same step of ⌘Z, and the dates its bar was carried along the days to (`withDates`).
      moveRows: cellAdapter && adapter && !readOnly ? (rowIds, target, shownIds, context, values, withDates) => {
        const now = currentSnapshot.current, byId = rowsById(now.rows);
        return moveShownRows(cellAdapter, now.view, shownIds.flatMap((id) => byId[id] ?? []), rowIds, target, () => isCurrent(context), movedRowsValues(now.properties, values), withDates);
      } : undefined,
      createDependency: (successor, predecessor, expectedRevision, context, id) => adapter?.createDependency(dataSource, successor, predecessor, expectedRevision,
        () => isCurrent(context), id, currentSnapshot.current.dependencyPropertyId) ?? Promise.resolve(false),
      deleteDependency: (edgeIds, expectedRevision, context, successorRowId, predecessorRowId) => adapter?.deleteDependency(dataSource, edgeIds, expectedRevision,
        () => isCurrent(context), { successorRowId, predecessorRowId, propertyId: currentSnapshot.current.dependencyPropertyId ?? "" }) ?? Promise.resolve(false),
      async loadMoreDependencies(cursor, visibleRowIds, context) {
        // A row made here that the server hasn't made yet is not asked about — the server knows no such row and
        // refused the whole read, every line gone till the bars changed again — and the links its own Blocked by
        // makes (a link released on "+ 새로 만들기") come with the first page, as the server makes them with it.
        const made = visibleRowIds.filter((rowId) => !rowNotYetMade(rowId)), shown = new Set(visibleRowIds);
        const now = currentSnapshot.current, predecessors = now.dependencyPropertyId ?? "";
        const answer = (edges: TimelineDependencyPage["edges"], hasMore = false, nextCursor: string | null = null) =>
          ({ dependencySnapshotIdentity: context.dependencyVisibleIdentity, edges, hasMore, nextCursor });
        try {
          const response = !adapter || revision < 1 || made.length === 0 ? null : await adapter.loadDependencies({
            cursor,
            dataSourceId: dataSource.id,
            expectedRevision: revision,
            signal: context.signal,
            visibleRowIds: made,
          });
          return answer([...response?.edges ?? [], ...cursor === null && revision > 0 ? linksNamedHere(now.rows, predecessors, shown, rowNotYetMade) : []],
            response?.hasMore, response?.nextCursor);
        } catch (error) {
          // Refused for a row the server doesn't have now — one brought back from the trash by ⌘⇧Z whose way back
          // is still being sent, or one gone elsewhere — the links are those the rows' own Blocked by draw, and the
          // page read again once it went reads them anew. Nothing failed to save: no notice (it said "변경 사항을
          // 저장하지 못했습니다." after a redone bar though the bar came back).
          if (!rowNotThere(error)) throw error;
          return answer(linksNamedHere(now.rows, predecessors, shown));
        }
      },
      isCurrent,
      onError,
      openRow: (rowId) => onOpenRow(rowId, "default"),
      openRowIn: onOpenRow,
      openPageIn: effectiveOpenPageIn(view),
      closeRow: onCloseRow,
      openRowContextMenu,
      openRowContextMenuFromElement,
      rowContextMenu,
      commitProperty: cellAdapter && !readOnly ? (property, context) => cellAdapter.commitProperties([property], () => isCurrent(context)) : undefined,
      // Several rows written together, one step of ⌘Z: a person's group given another person from its chip (GroupPersonPicker).
      commitRows: cellAdapter && !readOnly ? (rows, context) => cellAdapter.commitRows([...rows], () => isCurrent(context)) : undefined,
      trashRows: readOnly ? undefined : trashRows,
      duplicateRows: readOnly ? undefined : duplicateRows,
      openGroupSettings: onOpenGroupSettings,
      loadMoreRows: () => widen((current) => ({ count: current.count + loadMoreStep(view), made: current.made })),
      setRowLoadLimit: readOnly || !adapter ? undefined
        : (limit) => void adapter.updateView({ ...view, config: { ...view.config, initialLoadLimit: limit } }, () => true, true).catch(onError),
    };
  }, [subitems, readOnly, windowKey, adapter, cellAdapter, dataSource, dependencySnapshotIdentity, onError, onOpenGroupSettings,
    onOpenRow, onCloseRow, openRowContextMenu, openRowContextMenuFromElement, revision, rowContextMenu, trashRows, duplicateRows,
    view]);
  // Its table without a row shows a table's two actions there (TimelineTableNoResults).
  const queryShown = useMemo(() => ({ view, properties, bounds: nativeBoardQueryBounds, commands: noResults, openGroupSettings: onOpenGroupSettings }),
    [noResults, onOpenGroupSettings, properties, view]);
  // A row whose value is written in its table, gone from these rows, closes its editor (useHeldCellEditor).
  const inSource = useHeldRowSource(rows);
  return <TimelineQueryShownContext.Provider value={queryShown}>
    <HeldRowSourceContext.Provider value={inSource}>
      <TimelineView snapshot={snapshot} operations={operations} readOnly={readOnly || !adapter} />
    </HeldRowSourceContext.Provider>
  </TimelineQueryShownContext.Provider>;
}
