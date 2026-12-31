import { useMemo, useState, type ReactNode } from "react";
import { PageBodyDatabasePicker } from "@/components/product/PageBodyDatabasePicker";
import { useProductPages, type ProductPages } from "@/components/product/productPagesContext";
import { usePageBodyEditing } from "@/components/product/usePageBodyEditing";
import { usePageGraph, usePageGraphStore } from "@/lib/pageGraphStore";
import { StructuredEditor } from "@/StructuredEditor";
import type { Session } from "@/types";
import { DatabaseNamesAddressContext } from "./databaseFullPageLink";
import styles from "./FeedPostDatabase.module.css";

const noPages: ProductPages = { pages: [], mentionPages: [], setData: () => {} };
const noStatus = () => {};

/**
 * A database in a feed post as its post's page holds it, live: its name, its
 * tabs, its tools and "새로 만들기" as on the page, its rows to open, add and
 * edit under the page's permission, while the words around it stay as read.
 * The page's own editor draws its block alone (StructuredEditor onlyBlockId)
 * as it stands on its page, its title row and all, as a pinned database on
 * Home is drawn, and the feed's address names none of its views; `fallback`,
 * its table as last read, stands in until that comes, and where it can't.
 */
export function FeedPostDatabase({ session, rowId, workspaceId, blockId, readOnly, fallback }: {
  session: Session;
  /** The post's page. */
  rowId: string;
  workspaceId: string;
  /** The database's block in its body. */
  blockId: string;
  readOnly: boolean;
  fallback: ReactNode;
}) {
  const product = useProductPages() ?? noPages;
  // Its page's graph, held apart from the open page's.
  const store = usePageGraphStore();
  const graph = usePageGraph(store);
  const [databasePickerOpen, setDatabasePickerOpen] = useState(false);
  const page = useMemo(() => ({ id: rowId, workspaceId }), [rowId, workspaceId]);
  const body = usePageBodyEditing({
    bootstrapRevision: 0, graph, setGraph: store.set, onStatus: product.onStatus ?? noStatus, page,
    pages: product.pages, mentionPages: product.mentionPages, organizationId: product.organizationId,
    refreshPages: product.refreshPages, session, setData: product.setData, setDatabasePickerOpen, workspaceId,
    mutationOutbox: product.mutationOutbox, mayBeRefused: true,
  });
  if (!graph.blocks.some((block) => block.id === blockId)) return <>{fallback}</>;
  return (
    <div className={styles.live} data-feed-database={blockId} data-feed-database-live="true"><DatabaseNamesAddressContext.Provider value={false}>
      <StructuredEditor
        onlyBlockId={blockId}
        pageStarter={false}
        showPageOutline={false}
        readOnly={readOnly || !body.graphCanEdit}
        // One who may comment on its page comments on its cells, as there.
        canComment={body.graphCanEdit || body.graphCanSuggest}
        pageId={rowId}
        workspaceId={workspaceId}
        session={session}
        collaborationDocument={body.collaboration.document}
        mentionSnapshot={body.mentionSnapshot}
        graph={graph}
        boardAdapter={body.boardAdapter}
        databaseViewAdapter={body.databaseViewAdapter}
        tableAdapter={body.tableAdapter}
        timelineAdapter={body.timelineAdapter}
        formService={body.formService}
        loading={body.graphLoading || body.collaboration.status === "loading"} unavailable={body.graphUnavailable}
        pendingToolbarDataSourceIds={body.pendingToolbarDataSourceIds}
        {...body.editorBridge}
        onAddParagraph={body.editorActions.addParagraph}
        onAddDatabase={body.editorActions.addDatabase}
        databaseStart={body.editorActions.databaseStart}
        onChangeParagraph={body.editorActions.changeParagraph}
        onAddProperty={body.addGraphProperty}
        onConfiguredView={body.applyConfiguredFormView}
      />
      {databasePickerOpen && (
        <PageBodyDatabasePicker actions={body.editorActions} onClose={() => setDatabasePickerOpen(false)} />
      )}
    </DatabaseNamesAddressContext.Provider></div>
  );
}
