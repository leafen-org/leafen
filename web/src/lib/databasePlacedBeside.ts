import type { Dispatch, SetStateAction } from "react";
import {
  blockInPlace, createLinkedInlineDatabase,
  type ContentGraph, type GraphBlock, type GraphDatabaseContainer, type GraphDataSource, type GraphOperation, type GraphProperty,
  type GraphView, type GraphViewType,
} from "@/contentGraph";
import { bringNewDatabaseUp } from "@/components/database/newDatabaseScroll";
import { markDashboardMade } from "@/components/database/dashboardJustMade";
import { DEFAULT_DATABASE_TITLE } from "@/components/editor/databaseTitles";
import { placeNewDatabase } from "@/components/editor/editorGraphModel";
import { choosePageBlocks, notePageGraphChange } from "@/components/editor/pageUndo";
import { overlayPendingGraphOperations } from "@/components/product/pendingGraphOverlay";
import { withLinkedSourceFrame } from "@/components/product/sourceLinkStep";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import { beginLinkedViewMaking, linkedStarterViewConfig } from "@/lib/databaseStarterLinked";
import { requestDatabaseStartPanel } from "@/lib/databaseStartPanel";
import { createStartedDatabase, slashViewName } from "@/lib/databaseViewStart";
import { databaseEditableAlone } from "@/lib/databaseEditableAlone";
import { databaseMadeWith } from "@/lib/databaseMadeWith";
import { markFreshDatabase } from "@/lib/freshDatabases";
import { newDatabaseNames } from "@/lib/fullPageDatabase";
import { takeViewMadeStep } from "@/lib/graphViewSteps";
import { databaseBlockMembers, databaseBlockTabs, withDatabaseBlockMembers } from "@/lib/nativeDataSourceManagement";
import { shownBlockElement } from "@/lib/shownBlockCopy";

// What a database takes no longer goes beside it (databaseSourceHistory.ts):
// a view of another database's source in a linked view of its own, a source
// of its own in a database of its own, right under it on its page.

/** A database made to go beside another, drawn until the page is read again. */
export type DatabaseBeside = {
  block: GraphBlock;
  container: GraphDatabaseContainer;
  operations: GraphOperation[];
  views: GraphView[];
  dataSource?: GraphDataSource;
  properties?: GraphProperty[];
  /** The other database's source it shows, drawn as its frame until its page is read (withLinkedSourceFrame). */
  source?: DatabaseContainerSource;
  /** Chosen once it stands: it opens no window of its own. */
  chosen?: boolean;
};

/**
 * A linked view of a source: one asking which of the source's views to take
 * ("새 보기"), in a layout chosen already, or a copy of a view as it stands.
 */
export function linkedViewBeside(graph: ContentGraph, pageId: string, source: DatabaseContainerSource, from?: { type: GraphViewType } | { view: GraphView }): DatabaseBeside {
  const copied = from && "view" in from ? from.view : undefined;
  const asked = from && "type" in from ? from.type : "table";
  // A form or a dashboard, which a linked view is not, links as a table.
  const type = copied?.type ?? (asked === "form" || asked === "dashboard" ? "table" : asked);
  const { dashboardViewId: _dashboard, ...config } = copied?.config ?? {};
  void _dashboard;
  const made = createLinkedInlineDatabase(graph.blocks, pageId, {
    containerId: source.id, dataSourceId: source.dataSourceId, viewType: type, viewName: copied?.name ?? "",
    viewConfig: copied ? config : linkedStarterViewConfig(source, type),
  });
  if (!copied) beginLinkedViewMaking(made.view.id);
  return { block: made.block, container: made.container, operations: made.operations, views: [made.view], source, chosen: Boolean(copied) };
}

/** A new empty database, its start panel open. */
export function newDatabaseBeside(graph: ContentGraph, pageId: string): DatabaseBeside {
  const made = createStartedDatabase(graph.blocks, DEFAULT_DATABASE_TITLE, pageId, newDatabaseNames());
  markFreshDatabase(made.dataSource.id, made.properties.length);
  requestDatabaseStartPanel(made.block.id, {});
  return made;
}

/** A dashboard with no widget yet, open to edit, as "/대시보드 보기" makes one. */
export function dashboardBeside(graph: ContentGraph, pageId: string): DatabaseBeside {
  const made = createStartedDatabase(graph.blocks, DEFAULT_DATABASE_TITLE, pageId, newDatabaseNames(), { type: "dashboard", name: slashViewName("dashboard") });
  markDashboardMade(made.views[0].id);
  return made;
}

/** The page's graph with the database standing in it. */
export function withDatabaseBeside(graph: ContentGraph, made: DatabaseBeside, blocks: GraphBlock[], container: GraphDatabaseContainer): ContentGraph {
  const shown: ContentGraph = {
    ...graph, blocks,
    databaseContainers: [...graph.databaseContainers.filter(({ id }) => id !== container.id), container],
    dataSources: made.dataSource ? [...graph.dataSources, made.dataSource] : graph.dataSources,
    views: [...graph.views, ...made.views],
    properties: made.properties ? [...graph.properties, ...made.properties] : graph.properties,
  };
  return made.source ? withLinkedSourceFrame(shown, made.source) : shown;
}

/** A view just made in a database to ask for a source, or the empty source just added to it, which goes from it. */
export type DatabaseLeaving = { viewId?: string; dataSourceId?: string };

function leavingOperations(block: GraphBlock, graph: ContentGraph, leaving: DatabaseLeaving | undefined): GraphOperation[] {
  if (!leaving?.viewId && !leaving?.dataSourceId) return [];
  const { own, linked } = databaseBlockMembers(block);
  const goes = (view: GraphView) => view.id === leaving.viewId || (Boolean(leaving.dataSourceId) && view.dataSourceId === leaving.dataSourceId && !view.containerId);
  const tabs = databaseBlockTabs(block, graph.views), stays = tabs.filter((view) => !goes(view));
  // A database keeps a view to show, and a source; the source added stays once it holds a row.
  if (stays.length === 0 || (leaving.dataSourceId && (own.length < 2 || graph.rows.some((row) => row.dataSourceId === leaving.dataSourceId)))) return [];
  const selected = tabs.some((view) => view.id === block.content.viewId && goes(view)) ? stays[0].id : undefined;
  if (leaving.dataSourceId) {
    return [
      { kind: "upsertBlock", block: { ...blockInPlace(withDatabaseBlockMembers(block, own.filter((id) => id !== leaving.dataSourceId), linked, selected)),
        madeWith: databaseMadeWith([leaving.dataSourceId]) } },
      { kind: "deleteDataSource", dataSourceDeletion: { id: leaving.dataSourceId } },
    ];
  }
  return [
    ...(selected ? [{ kind: "upsertBlock" as const, block: blockInPlace({ ...block, content: { ...block.content, viewId: selected } }) }] : []),
    { kind: "deleteView", viewDeletion: { id: leaving.viewId! } },
  ];
}

export type DatabaseBesidePlacing = {
  /** Whether the reader may put blocks on the database's page: not one it is shared with alone. */
  canPlaceBeside(block: GraphBlock): boolean;
  /**
   * Puts what `make` makes right under the database, shown at the press and
   * saved behind it, one step of the page's ⌘Z; `leaving` goes from the
   * database with it, no step of its own. The block it stands as, or null.
   */
  placeBeside(block: GraphBlock, make: (graph: ContentGraph, pageId: string) => DatabaseBeside, leaving?: DatabaseLeaving): string | null;
  /** Takes `leaving` out of the database alone, what it was for going elsewhere. */
  leaveSource(block: GraphBlock, leaving: DatabaseLeaving): void;
};

/** The page's writer of the databases put beside one of its own. */
export function databaseBesideWriter({ graph, pageId, persistGraphOperations, rereadGraph, setGraph, dropStep }: {
  graph: ContentGraph;
  pageId: string | null;
  persistGraphOperations(pageId: string, operations: GraphOperation[]): Promise<boolean>;
  rereadGraph(pageId: string): Promise<boolean>;
  setGraph: Dispatch<SetStateAction<ContentGraph>>;
  /** Takes a step out of the page's history. */
  dropStep(key: string): void;
}): DatabaseBesidePlacing {
  // A view made to ask for the source goes with the step that made it: ⌘Z then takes back what was done before it.
  const forgetMade = (leaving: DatabaseLeaving | undefined) => {
    const key = leaving?.viewId && takeViewMadeStep(leaving.viewId);
    if (key) dropStep(key);
  };
  return {
    canPlaceBeside: (block) => Boolean(pageId) && !databaseEditableAlone(graph, { blockId: block.id }),
    placeBeside(block, make, leaving) {
      const standing = graph.blocks.find(({ id }) => id === block.id);
      if (!pageId || !standing) return null;
      const left = leavingOperations(standing, graph, leaving);
      const before = left.length ? overlayPendingGraphOperations(graph, left) : graph;
      const made = make(before, pageId), choice = { lineId: block.id, replaceLine: false };
      const placed = placeNewDatabase(before, made, choice);
      if (!placed) return null;
      const show = (current: ContentGraph) => {
        const now = left.length ? overlayPendingGraphOperations(current, left) : current;
        const here = placeNewDatabase(now, made, choice);
        return here ? withDatabaseBeside(now, made, here.blocks, here.container) : now;
      };
      if (left.length) forgetMade(leaving);
      setGraph(show);
      notePageGraphChange({ pageId, before, after: withDatabaseBeside(before, made, placed.blocks, placed.container), operations: placed.operations });
      revealDatabaseBeside(pageId, made);
      void persistGraphOperations(pageId, [...left, ...placed.operations]).then(() => rereadGraph(pageId)).catch(() => undefined);
      return made.block.id;
    },
    leaveSource(block, leaving) {
      const standing = graph.blocks.find(({ id }) => id === block.id);
      const left = pageId && standing ? leavingOperations(standing, graph, leaving) : [];
      if (!pageId || !left.length) return;
      forgetMade(leaving);
      setGraph((current) => overlayPendingGraphOperations(current, left));
      void persistGraphOperations(pageId, left).then(() => rereadGraph(pageId)).catch(() => undefined);
    },
  };
}

/** Brings the database up where it stands low in the window, chosen where it opens no window of its own. */
function revealDatabaseBeside(pageId: string, made: DatabaseBeside) {
  let frames = 30;
  const look = () => {
    const host = shownBlockElement(made.block.id);
    if (!host) {
      if (--frames > 0) window.requestAnimationFrame(look);
      return;
    }
    bringNewDatabaseUp(host);
    if (made.chosen) choosePageBlocks(pageId, [made.block.id]);
  };
  window.requestAnimationFrame(look);
}
