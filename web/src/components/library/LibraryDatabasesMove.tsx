import { Suspense } from "react";
import type { MovePopoverAnchor } from "@/components/movePopoverPlacement";
import { BlockMoveToDialog } from "@/components/editor/BlockMoveToDialog";
import { blockMoveRefusal } from "@/components/editor/turnedLinesBack";
import { useProductPages } from "@/components/product/productPagesContext";
import { lazyScreen } from "@/lib/lazyScreen";
import type { Page, Session } from "@/types";
import type { LibraryPageActions } from "./LibrarySelectionBar";
import { moveDatabaseBlocks } from "@/components/sidebar/sidebarDatabaseBlock";
import { useDatabasesMove } from "@/components/sidebar/useDatabasesMove";
import type { DatabaseAlone } from "./libraryDatabaseChanges";
import type { MovedAlong } from "@/components/useMoveRest";

const MoveToDialog = lazyScreen(() => (
  import("@/components/MoveToDialog").then(({ MoveToDialog: Dialog }) => ({ default: Dialog }))
), { typedOnOpen: true });

/**
 * "옮기기" on several rows chosen in the library, databases a page's body
 * holds opened alone among them, as Notion's library offers it (seen
 * 2026-12-08: "블록 2개"): with pages, the pages' window moves them and the
 * databases follow onto the page they went under (none follows to a
 * place's top, which takes no block), counted in its notice and put back by
 * its "실행 취소" (MovedAlong); databases alone, the block window moves them
 * all onto the page chosen, as a sidebar row's moves one, with its notice
 * (useDatabasesMove).
 */
export function LibraryDatabasesMove({ session, workspaceId, pages, databases, actions, anchor, onClose, onMoved, onUndo }: {
  session: Session;
  workspaceId: string;
  /** The pages chosen beside them, full-page databases among them. */
  pages: readonly Page[];
  databases: readonly DatabaseAlone[];
  actions: LibraryPageActions;
  anchor: MovePopoverAnchor;
  onClose(): void;
  onMoved(): void;
  /** What the notice's "실행 취소" does besides putting them back: the rows are chosen again. */
  onUndo?: () => void;
}) {
  const productPages = useProductPages();
  const moveAlone = useDatabasesMove(session);
  // They go after the window closes, which answers on the next frame; refused, it says so and they
  // stay, with none for the notice's "실행 취소" to put back.
  const refused = (error: unknown) => {
    actions.onStatus?.(blockMoveRefusal(error), "error");
    return async () => undefined;
  };
  const along: MovedAlong = {
    count: databases.length,
    move: (pageId) => moveDatabaseBlocks(session, databases, pageId).then((back) => {
      void productPages?.refreshPages?.();
      return () => back().then(() => { void productPages?.refreshPages?.(); });
    }, refused),
  };
  if (pages.length > 0) {
    return (
      <Suspense fallback={null}>
        <MoveToDialog pageId={pages[0].id} alsoPageIds={pages.slice(1).map((page) => page.id)} pages={actions.pages} session={session} anchor={anchor}
          along={along} onClose={onClose} onMoved={onMoved} onUndo={onUndo} onPageChange={actions.onPageChange} onStatus={actions.onStatus} />
      </Suspense>
    );
  }
  return (
    <BlockMoveToDialog blockId={databases[0].containerId} sourcePageId={databases[0].pageId} workspaceId={workspaceId}
      pages={actions.pages} session={session} anchor={anchor} databaseMoving onClose={onClose}
      madeHere onChooseDestination={(_id, _signal, destination) => moveAlone(databases.map((database) => ({ ...database, title: "" })), destination, onUndo)}
      onMoved={onMoved} onPageChange={actions.onPageChange} onStatus={actions.onStatus} />
  );
}
