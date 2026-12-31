import type { ProductStatusSink } from "@/lib/productStatus";
import i18next from "i18next";
import { api } from "@/api";
import { userErrorText } from "@/lib/settingsErrors";
import type { ContentGraph, GraphBlock, GraphOperation, GraphView } from "@/contentGraph";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import { databaseEditableAlone } from "@/lib/databaseEditableAlone";
import { readSourcePages } from "@/lib/databaseSourceReading";
import type { DatabaseDataSourceMoveBackRequest, DatabaseDataSourceMoveRequest } from "@/databaseDataSourceWire.generated";
import { LeafenApiError } from "@/apiTransport";
import { newId } from "@/lib/ids";
import { sentUntilAnswered } from "@/lib/unansweredRequests";
import { searchWorkspacePages } from "@/lib/workspacePageSearch";
import { readDatabaseStarterSourceViews } from "@/databaseStarterApi";
import { SOURCES_TO_BUILD_ON } from "@/lib/starterDatabaseSources";
import type { Page, Session } from "@/types";
import {
  addDataSourceOperations,
  adoptSourceViewOperations,
  linkDataSourceOperations,
  switchViewDataSourceOperations,
  unlinkDataSourceOperations,
} from "@/lib/nativeDataSourceManagement";

// A page's manager of its databases' sources: it writes the membership
// changes nativeDataSourceManagement.ts builds and rereads the page after
// each, and asks the server to move, trash or restore an own source and to
// list the sources and pages to link.

/** A move's state, and where it went with the table view it made there (which its undoing takes away). */
export type DataSourceMoved = { status: "moved" | "moving"; databaseId?: string; viewId?: string };

export type NativeDataSourceManager = {
  add(block: GraphBlock, labels: { title: string; titleProperty: string; view: string; id?: string; viewId?: string }): Promise<boolean>;
  link(block: GraphBlock, candidate: DatabaseContainerSource, starter?: { viewId: string; name: string }): Promise<boolean>;
  switchView(block: GraphBlock, viewId: string, candidate: DatabaseContainerSource, defaults: Record<string, unknown>): Promise<boolean>;
  unlink(block: GraphBlock, dataSourceId: string): Promise<boolean>;
  move(dataSourceId: string, target: DatabaseDataSourceMoveRequest): Promise<DataSourceMoved | null>;
  /** Undoes a move of the source alone; "refused" when the databases no longer allow it. */
  moveBack(dataSourceId: string, back: DatabaseDataSourceMoveBackRequest): Promise<"moved" | "moving" | "refused" | null>;
  trash(dataSourceId: string): Promise<boolean>;
  /** Takes a source just sent to the trash back, as the notice's "실행 취소". */
  restore(dataSourceId: string): Promise<boolean>;
  loadCandidates(query: string, signal: AbortSignal, upTo?: number, toBuildOn?: boolean): Promise<DatabaseContainerSource[]>;
  /** A source's views in its own database, page by page. */
  loadSourceViews(candidate: DatabaseContainerSource, cursor: string | undefined, signal: AbortSignal): Promise<{ views: GraphView[]; nextCursor?: string }>;
  adoptView(viewId: string, saved: GraphView): Promise<boolean>;
  loadPages(query: string, signal: AbortSignal): Promise<Page[]>;
  /**
   * Whether the reader may change which sources a database holds — add one or link another's, take one off, to the trash
   * or into another database: the page's writers may, and not who edits the database alone (databaseEditableAlone).
   */
  sourcesChange(block: GraphBlock): boolean;
  reread(): Promise<boolean>;
};

export function createNativeDataSourceManager({
  graph,
  pageId,
  workspaceId,
  session,
  persistGraphOperations,
  rereadGraph,
  setMessage,
}: {
  graph: ContentGraph;
  pageId: string;
  workspaceId: string;
  session: Session;
  persistGraphOperations(pageId: string, operations: GraphOperation[]): Promise<boolean>;
  rereadGraph(pageId: string): Promise<boolean>;
  setMessage: ProductStatusSink;
}): NativeDataSourceManager {
  // The server records each database's membership; the page is reread after
  // every change so the membership and views shown match it.
  async function write(operations: GraphOperation[] | null) {
    if (!operations || !await persistGraphOperations(pageId, operations)) return false;
    await rereadGraph(pageId);
    return true;
  }
  const sourcesChange = (block: GraphBlock) => !databaseEditableAlone(graph, { blockId: block.id });
  return {
    sourcesChange,
    reread: () => rereadGraph(pageId),
    add: (block, labels) => write(addDataSourceOperations(block, labels.title, labels.titleProperty, labels.view, labels.id, graph, labels.viewId)),
    link: (block, candidate, starter) => write(linkDataSourceOperations(block, graph, candidate, starter)),
    switchView: (block, viewId, candidate, defaults) => write(switchViewDataSourceOperations(block, graph, viewId, candidate, defaults, !sourcesChange(block))),
    unlink: (block, dataSourceId) => write(unlinkDataSourceOperations(block, graph, dataSourceId)),
    // A move or its undoing whose answer never came may have been made: it goes again under its request ID once the
    // server may answer, which answers the move it took (sentUntilAnswered) — never told it couldn't be checked while
    // the server moved the source, nor made twice (2026-12-11, NAS-class server: a move's answer held past the 30 s a
    // write is waited for said so and offered no undo, the source moved).
    async move(dataSourceId, target) {
      try {
        const asked = { ...target, requestId: newId() };
        const { status, databaseId, viewId } = await sentUntilAnswered(() => api.moveDatabaseDataSource(session, pageId, dataSourceId, asked));
        await rereadGraph(pageId);
        return { status: status === "moving" ? "moving" : "moved", databaseId, viewId };
      } catch (error) {
        setMessage(userErrorText(error, i18next.t("databaseView:toast.couldntMoveDataSource")), "error");
        return null;
      }
    },
    async moveBack(dataSourceId, back) {
      try {
        const asked = { ...back, requestId: newId() };
        const { status } = await sentUntilAnswered(() => api.moveDatabaseDataSourceBack(session, pageId, dataSourceId, asked));
        await rereadGraph(pageId);
        return status === "moving" ? "moving" : "moved";
      } catch (error) {
        if (error instanceof LeafenApiError && error.status >= 400 && error.status < 500) return "refused";
        setMessage(userErrorText(error, i18next.t("databaseView:toast.couldntMoveDataSource")), "error");
        return null;
      }
    },
    async trash(dataSourceId) {
      try {
        await api.trashDatabaseDataSource(session, pageId, dataSourceId);
        await rereadGraph(pageId);
        return true;
      } catch (error) {
        setMessage(userErrorText(error, i18next.t("databaseView:toast.couldntTrashDataSource")), "error");
        return false;
      }
    },
    async restore(dataSourceId) {
      try {
        await api.restoreDatabaseDataSource(session, pageId, dataSourceId);
        await rereadGraph(pageId);
        return true;
      } catch (error) {
        setMessage(userErrorText(error, i18next.t("databaseView:toast.couldntRestoreDataSource")), "error");
        return false;
      }
    },
    // The sources to link, a page or with `upTo` that many (readSourcePages); to build a new view on,
    // "기존 데이터 소스 연결하기", People left out, while a view's own "데이터베이스" turns to it too
    // (SOURCES_TO_BUILD_ON). Unsearched, both lead with those held in the pages the reader visited
    // (databaseContainersApi).
    loadCandidates: async (query, signal, upTo, toBuildOn) => (await readSourcePages((cursor, limit) => api.databaseContainerSources(
      session, workspaceId, query, { cursor, limit: limit ?? 25, signal, leadsHeld: true, ...(toBuildOn ? SOURCES_TO_BUILD_ON : {}) }), { upTo })).items,
    loadSourceViews: (candidate, cursor, signal) => readDatabaseStarterSourceViews(session, candidate.id, candidate.dataSourceId, cursor, signal),
    adoptView: (viewId, saved) => write(adoptSourceViewOperations(graph, viewId, saved)),
    async loadPages(query, signal) {
      const response = await searchWorkspacePages(session, query, 10, workspaceId, { signal });
      return response.pages;
    },
  };
}
