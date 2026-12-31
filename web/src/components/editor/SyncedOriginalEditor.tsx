import { useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import { useOpenPageGraphStore, usePageGraph, usePageGraphStore } from "@/lib/pageGraphStore";
import { useProductPages, type ProductPages } from "@/components/product/productPagesContext";
import { PageBodyDatabasePicker } from "@/components/product/PageBodyDatabasePicker";
import { usePageBodyEditing } from "@/components/product/usePageBodyEditing";
import { StructuredEditor } from "@/StructuredEditor";
import type { Session } from "@/types";
import { blockAnchor } from "@/lib/blockAddress";
import { pageHref } from "@/lib/navigation";
import { pushRoute } from "@/lib/router";
import { blockItemText } from "./blockItemLabels";
import { InnerBlocksRow } from "./InnerBlocksRow";
import styles from "./editorStyles.generated.module.css";
import { SyncedOriginalTrail } from "./syncedBlockContext";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { registerSyncedOriginalShown, type SyncedOriginalSide } from "./syncedCopyPlaces";
import { SyncedNoAccess, useSyncedOriginalDenied } from "./SyncedNoAccess";
import type { ProductStatusSink } from "@/lib/productStatus";

const noPages: ProductPages = { pages: [], mentionPages: [], setData: () => {} };
const noStatus = () => {};

type SyncedOriginalProps = {
  session: Session;
  /** The original's page. */
  pageId: string;
  /** The original: a block, or the page itself when it shows the page's whole body. */
  blockId: string;
  /**
   * Whether it shows the page's whole body: its editor then draws the page's
   * top level, inside the copy as a nested editor does, none of the page's
   * own (its title's caret, starter, outline, presence) coming with it.
   */
  wholePage?: boolean;
  workspaceId: string;
  readOnly: boolean;
  /** The copy that shows it, and the copy's page as its editor has it. */
  copy?: { blockId: string; page(): NativeEditorGraphAdapter };
  /** Its page, read, shows no such block: the copy asks where its original went (gone, or on another page). */
  onOriginalMissing?: () => void;
};

/**
 * How many copies of other pages' originals are drawn one inside another:
 * each brings its page and an editor of its own, and two in each original
 * double at every page. One deeper says so in a row, which goes to its
 * original on its page.
 */
const COPIES_DRAWN_DEEP = 5;

export function SyncedOriginalEditor(props: SyncedOriginalProps) {
  // The open page's own ID stands first in it.
  const deep = useContext(SyncedOriginalTrail).length > COPIES_DRAWN_DEEP;
  if (!deep) return <DrawnOriginal {...props} />;
  const { pageId, blockId, wholePage } = props;
  return <InnerBlocksRow elsewhere open={() => pushRoute(pageHref(pageId) + (wholePage ? "" : blockAnchor(pageId, blockId)))} />;
}

/**
 * A copy of a synced block on another page edits its original's content in
 * place, with the page editor of the original's page and under that page's
 * permission, as a synced block is edited from every page it is in.
 * Blocks move by keys across the copy's edge between the two pages
 * (syncedCopyMove).
 */
function DrawnOriginal({ session, pageId, blockId, workspaceId, readOnly, copy, wholePage = false, onOriginalMissing }: SyncedOriginalProps) {
  const product = useProductPages() ?? noPages;
  const trail = useContext(SyncedOriginalTrail);
  // The way in from the open page, which a copy standing on it starts.
  const openPage = trail.length ? null : copy?.page().pageId ?? null;
  const inner = useMemo(() => [...trail.length ? trail : openPage ? [openPage] : [], blockId], [trail, openPage, blockId]);
  // Held apart, so blocks crossing the copy's edge show where they go at the press (syncedCopyMove).
  const store = usePageGraphStore();
  const graph = usePageGraph(store);
  const setGraph = store.set;
  const copyStore = useOpenPageGraphStore();
  const [databasePickerOpen, setDatabasePickerOpen] = useState(false);
  const page = useMemo(() => ({ id: pageId, workspaceId }), [pageId, workspaceId]);
  // Until the original shows, a read of its page that failed says nothing: the copy's place says what is the matter
  // — that the reader can't open it (SyncedNoAccess), or that it can't be had — with no error notice over it.
  const showsOriginal = useRef(false);
  showsOriginal.current = wholePage ? graph.blocks.length > 0 : graph.blocks.some((block) => block.id === blockId);
  const productStatus = product.onStatus ?? noStatus;
  const [readFailed, setReadFailed] = useState(false);
  const onStatus = useCallback<ProductStatusSink>((message, tone) => {
    if (tone !== "error" || showsOriginal.current) productStatus(message, tone);
    else setReadFailed(true);
  }, [productStatus]);
  const body = usePageBodyEditing({
    bootstrapRevision: 0, graph, setGraph, onStatus, page,
    pages: product.pages, mentionPages: product.mentionPages, organizationId: product.organizationId,
    refreshPages: product.refreshPages, session, setData: product.setData, setDatabasePickerOpen, workspaceId,
    mutationOutbox: product.mutationOutbox, mayBeRefused: true,
  });
  const canEdit = !readOnly && body.graphCanEdit;
  const side = useRef<SyncedOriginalSide | null>(null);
  side.current = {
    pageId, workspaceId, session, graph, graphSync: body.editorBridge?.graphSync, readOnly: !canEdit,
    collaborationDocument: body.collaboration.document, store, copyStore,
  };
  const copyPageId = copy?.page().pageId, copyId = copy?.blockId;
  useEffect(() => copyPageId && copyId ? registerSyncedOriginalShown(copyPageId, copyId, () => side.current!) : undefined, [copyId, copyPageId]);
  const moveContext = body.editorBridge && copy ? { ...body.editorBridge.moveContext, syncedCopy: copy } : body.editorBridge?.moveContext;
  const missing = !body.graphLoading && (wholePage ? body.graphUnavailable || graph.blocks.length === 0 : !showsOriginal.current);
  const notOnPage = missing && !wholePage && !readFailed && !body.graphUnavailable && !body.graphDenied;
  const askWhere = useRef(onOriginalMissing);
  askWhere.current = onOriginalMissing;
  useEffect(() => { if (notOnPage) askWhere.current?.(); }, [notOnPage]);
  // The server's answer to the original's own read that it isn't the reader's says so at once; a read that failed otherwise asks.
  const asked = useSyncedOriginalDenied(session, pageId, missing && readFailed && !body.graphDenied);
  if (missing && body.graphDenied || asked) return <SyncedNoAccess session={session} pageId={pageId} />;
  if (wholePage ? body.graphUnavailable : !showsOriginal.current) {
    return body.graphLoading || (readFailed && asked === null) ? null : <div className={styles.syncedMissing}>{blockItemText("synced.unavailable")}</div>;
  }
  return (
    <SyncedOriginalTrail.Provider value={inner}>
      <StructuredEditor
        rootBlockId={wholePage ? null : blockId}
        embeddedBody={wholePage}
        readOnly={!canEdit}
        canComment={body.graphCanEdit || body.graphCanSuggest}
        pageId={pageId}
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
        loading={body.graphLoading || body.collaboration.status === "loading"}
        pendingToolbarDataSourceIds={body.pendingToolbarDataSourceIds}
        {...body.editorBridge}
        moveContext={moveContext}
        onAddParagraph={body.editorActions.addParagraph}
        onAddDatabase={body.editorActions.addDatabase}
        onChangeParagraph={body.editorActions.changeParagraph}
        onAddProperty={body.addGraphProperty}
        onConfiguredView={body.applyConfiguredFormView}
      />
      {databasePickerOpen && (
        <PageBodyDatabasePicker actions={body.editorActions} onClose={() => setDatabasePickerOpen(false)} />
      )}
    </SyncedOriginalTrail.Provider>
  );
}
