import type { ContentGraph } from "@/contentGraph";
import type { EditorMoveContext } from "@/components/editor/editorRuntimeTypes";
import { StructuredEditor } from "@/StructuredEditor";
import { SuggestingModeContext } from "@/components/editor/suggestingMode";
import type { PageGraphStore } from "@/lib/pageGraphStore";
import { pageLookup } from "@/lib/pageArchive";
import { pageTrashRoot } from "@/lib/pageTrash";
import type { Page, Session } from "@/types";
import type { useDatabasePageLocks } from "./databasePageLocks";
import { pageLockHoldsBody } from "./pageLockHoldsBody";
import type { usePageBodyEditing } from "./usePageBodyEditing";
import type { usePageSuggesting } from "./usePageSuggesting";
import { WithPageGraph } from "./WithPageGraph";
import { trashedAloneBlock } from "@/lib/trashedDatabaseAlone";

type PageBodyEditing = ReturnType<typeof usePageBodyEditing>;

/**
 * The open page's body in the page area: the editor drawn with the graph the
 * caller picks from the page's (its Home, its wiki's database), as the page's
 * lock, trash, access and suggesting leave it to edit.
 */
export function AuthenticatedPageEditor({
  page, pickGraph, onlyBlockId, body, pages, session, graphStore, lockedForMe, suggesting, databasePageLock, inlineDatabaseBlockId, moveContext,
}: {
  page: Page;
  pickGraph: (graph: ContentGraph) => ContentGraph;
  onlyBlockId?: string;
  body: PageBodyEditing;
  pages: Page[];
  session: Session;
  graphStore: PageGraphStore;
  lockedForMe: boolean;
  suggesting: ReturnType<typeof usePageSuggesting>;
  databasePageLock: ReturnType<typeof useDatabasePageLocks>;
  /** The page's inline database opened alone, if one is. */
  inlineDatabaseBlockId?: string;
  /** Its moves and its page blocks' page menu (usePageEditorMoveContext). */
  moveContext: EditorMoveContext | undefined;
}) {
  const {
    addGraphProperty, applyConfiguredFormView, boardAdapter, collaboration, databaseViewAdapter, editorActions, editorBridge, formService,
    graphCanEdit, graphCanSuggest, graphLoading, graphUnavailable, mentionSnapshot, pendingToolbarDataSourceIds, tableAdapter, timelineAdapter,
  } = body;
  const pageLocked = pageLockHoldsBody(page, lockedForMe,
    onlyBlockId && onlyBlockId === inlineDatabaseBlockId ? onlyBlockId : undefined),
    writable = !pageTrashRoot(page, pageLookup(pages)) && graphCanEdit, editable = writable && !pageLocked;
  // A page read for its databases alone has no body of the reader's: its databases take their edits, as a suggestion's
  // body leaves them (the server takes changes within those databases alone).
  const alone = Boolean(page.databasesAlone?.length), readOnly = !editable || suggesting.active || alone;
  const lock = databasePageLock(page, graphCanEdit);
  const loading = graphLoading || collaboration.status === "loading";
  return (
    <SuggestingModeContext.Provider value={suggesting.mode}><WithPageGraph store={graphStore} pick={pickGraph}>{(editorGraph) => (
    <StructuredEditor
      // An inline database alone in the trash, opened alone, reads as it was (lib/trashedDatabaseAlone.ts).
      readOnly={readOnly || trashedAloneBlock(editorGraph, onlyBlockId)}
      databaseStructureLocked={lockedForMe && page.kind === "database"} databasesWritable={editable && (suggesting.active || alone)} databasesLockable={writable && pageLocked && !suggesting.active}
      sharedDatabasesWritable={!pageTrashRoot(page, pageLookup(pages)) && !pageLocked}
      canComment={graphCanEdit || graphCanSuggest}
      databasePageLock={lock}
      pageId={page.id}
      workspaceId={page.workspaceId}
      session={session}
      collaborationDocument={collaboration.document}
      mentionSnapshot={mentionSnapshot}
      graph={editorGraph}
      boardAdapter={boardAdapter}
      databaseViewAdapter={databaseViewAdapter}
      tableAdapter={tableAdapter}
      timelineAdapter={timelineAdapter}
      formService={formService}
      loading={loading} unavailable={graphUnavailable}
      pendingToolbarDataSourceIds={pendingToolbarDataSourceIds}
      {...editorBridge}
      moveContext={moveContext}
      onAddParagraph={editorActions.addParagraph}
      onAddDatabase={editorActions.addDatabase}
      starter={editorActions.pageStarter} databaseStart={editorActions.databaseStart}
      fixedBody={page.kind === "database" || Boolean(onlyBlockId)}
      onlyBlockId={onlyBlockId ?? null}
      onChangeParagraph={editorActions.changeParagraph}
      onAddProperty={addGraphProperty}
      onConfiguredView={applyConfiguredFormView}
    />)}</WithPageGraph></SuggestingModeContext.Provider>
  );
}
