import type { TFunction } from "i18next";
import { droppedBlockMove } from "@/components/editor/blockMoveHistory";
import { asPartOfStep } from "@/components/editor/pageUndo";
import { moveRefusalWords } from "@/lib/moveRefusalWords";
import { pageDuplicationDestinationLocked } from "@/lib/pageDuplicationService";
import { lockedForMeHere } from "@/lib/pageUnlockSession";
import type { PageNameReader } from "@/lib/pageNames";
import type { useProductToast } from "@/lib/productToast";
import type { Page } from "@/types";
import { confirmMoveUnder, confirmPlaceMove, readMoveReachAhead } from "../movePrivateConfirm";
import { goToAction, movedMessage, movedNotice } from "../movedNotice";
import type { PageTreeRowContextValue } from "./pageTreeContext";
import { pageDropPlan, type PageTreeDropIntent } from "./pageTreeModel";
import type { SectionOrder } from "./sidebarSectionOrder";
import { editsInHope, editsOrUnread, movesOrUnread, movesPage, settleDragReads } from "./sidebarDragAccess";

export { editsOrUnread };

/** What a sidebar row's drops read and do, as the row has them. */
export type PageTreeRowDrops = {
  context: Pick<PageTreeRowContextValue, "session" | "store" | "pageAccess" | "canCreateRoot" | "privateRootClosed" | "onDuplicatePage" | "onPageMetadataChange"
    | "onPageChange" | "onTransferBlock">;
  page: Page;
  depth: number;
  sharedRoot: boolean;
  sectionOrder: SectionOrder | null;
  pageNames: PageNameReader;
  notify: ReturnType<typeof useProductToast>["notify"];
  t: TFunction;
  /** Calls off the row's operation under way and starts the next. */
  startOperation(): AbortController;
};

const aborted = (error: unknown) => error instanceof DOMException && error.name === "AbortError";

/**
 * A page or blocks dropped on a sidebar row: a page goes before, after or
 * inside it (a copy with ⌥), blocks into it. One the server refuses says
 * why, as every screen sending something somewhere says it (moveRefusalWords):
 * a page one may only view or comment on, a lock, another workspace — or
 * that it failed, when the server named no reason.
 */
export function pageTreeRowDrops(row: PageTreeRowDrops) {
  const { context, page, notify, t } = row;
  const { store, pageAccess } = context;
  const pageId = page.id;
  const plan = (draggedId: string, intent: PageTreeDropIntent, copy: boolean, pages = store.get().pages, canEditPage = pageAccess.canEdit,
    canMovePage = (id: string) => movesPage(pageAccess, id)) => pageDropPlan({
    copy, draggedPageId: draggedId, intent, pages, targetPageId: pageId, targetSharedRoot: row.sharedRoot,
    canEditPage, canMovePage, canCreateRoot: context.canCreateRoot, privateRootClosed: context.privateRootClosed,
  });
  // A page whose access isn't read yet takes a drag over it as one it may edit, and may move; the drop waits and judges (sidebarDragAccess).

  // A drag reads the page list as it is then, and what the move's question will read where it would land
  // (readMoveReachAhead), so its drop lands at once.
  function canDropPage(draggedId: string, intent: PageTreeDropIntent, copy: boolean) {
    const { pagesById } = store.get(), dragged = pagesById[draggedId], planned = plan(draggedId, intent, copy, undefined, editsInHope(pageAccess, dragged),
      (id) => movesOrUnread(pageAccess, id));
    if (planned && dragged && !copy) readMoveReachAhead(context.session, dragged, planned.teamspaceId,
      planned.teamspaceId === undefined && planned.parentId ? pagesById[planned.parentId] : undefined);
    return planned;
  }

  function canDropBlocks(sourcePageId: string, copy: boolean) {
    // A page unlocked for the reader in this tab takes them, as the server reads its lock (pageLockedFor).
    return !lockedForMeHere(page) && pageAccess.canEdit(pageId) && sourcePageId !== pageId
      && (copy || pageAccess.canEdit(sourcePageId));
  }

  async function dropPage(draggedId: string, intent: PageTreeDropIntent, copy: boolean) {
    // The pages the move asks about, read by now unless the drop came first (settleDragReads).
    await settleDragReads(pageAccess, [draggedId, store.get().pagesById[draggedId]?.parentId, pageId, page.parentId]);
    const { pages, pagesById } = store.get();
    const planned = plan(draggedId, intent, copy, pages);
    const dragged = pagesById[draggedId];
    if (!planned || !dragged) {
      notify(t(copy ? "pageTreeItem:cantCopyPageHere" : "pageTreeItem:cantMovePageHere"));
      return;
    }
    // A page moved to the top of private pages, or under a private page, is shared with no one; one that reaches others,
    // to a teamspace's top, takes its sharing.
    const title = row.pageNames.title(dragged);
    if (!copy && !(planned.teamspaceId === undefined && planned.parentId
      ? await confirmMoveUnder(context.session, dragged, title, pagesById[planned.parentId])
      : await confirmPlaceMove(context.session, dragged, title, planned.teamspaceId))) {
      return;
    }
    // Put by hand among the top rows of the private or shared pages, sorted by
    // last edit, it first asks to sort them by hand, and goes where it was put among them as they showed.
    const kept = row.sectionOrder && row.depth === 0 && intent !== "inside" ? await row.sectionOrder.toManual() : undefined;
    if (kept === null) return;
    const placed = kept?.size
      ? plan(draggedId, intent, copy, pages.map((each) => kept.has(each.id) ? { ...each, position: kept.get(each.id)! } : each)) ?? planned
      : planned;
    const controller = row.startOperation();
    try {
      // A copy is made where it goes, so a page under a locked page copies out.
      const subject = copy
        ? await context.onDuplicatePage(dragged, controller.signal, { parentId: placed.parentId })
        : dragged;
      // A move the server refuses is put back and said by the page's own change (changePageMetadata), with its reason.
      // A copy put in its place is the copy's own step of ⌘Z (usePageMenuActions duplicatePage), a move its own.
      const place = () => context.onPageMetadataChange(subject, placed, controller.signal), result = await (copy ? asPartOfStep(place) : place());
      if (controller.signal.aborted || result === false) return;
      context.onPageChange(typeof result === "object" ? result : { ...subject, ...placed });
      // Moved into the row's page it says where it went, with "이동" to that page, the row left folded as it
      // was; a page put between rows says nothing.
      if (intent === "inside" && !copy) {
        const place = { label: row.pageNames.title(page), pageId };
        notify(page.title.trim() ? movedNotice(t, { title }, place.label, 1) : movedMessage(t, { title, label: "", open: false }), "default",
          goToAction(t, place, pageId));
      }
    } catch (error) {
      if (aborted(error)) return;
      notify(copy && pageDuplicationDestinationLocked(error)
        ? t("pageTreeItem:cantCopyIntoLockedPage")
        : moveRefusalWords(error, t(copy ? "pageTreeItem:couldntCopyPage" : "pageTreeItem:couldntMovePage")), "error");
    }
  }

  async function dropBlocks(blockIds: string[], sourcePageId: string, copy: boolean) {
    if (blockIds.length === 0 || !canDropBlocks(sourcePageId, copy)) {
      notify(t(copy ? "pageTreeItem:cantCopyBlocksHere" : "pageTreeItem:cantMoveBlocksHere"));
      return;
    }
    // Moved from the page an editor shows, they leave it at the drop and the
    // move is one step of its ⌘Z, with no notice; refused, they are back and it says why (moveBlocksToPage).
    const move = !copy && page.kind !== "database" ? droppedBlockMove(sourcePageId) : undefined;
    if (move) {
      void move(blockIds, pageId).catch((error: unknown) => notify(moveRefusalWords(error, t("pageTreeItem:couldntMoveBlocks")), "error"));
      return;
    }
    const controller = row.startOperation();
    try {
      for (const blockId of blockIds) {
        await context.onTransferBlock({ blockId, copy, destinationPageId: pageId, signal: controller.signal, sourcePageId });
      }
      notify(t(copy ? "pageTreeItem:copiedBlocks" : "pageTreeItem:movedBlocks", { count: blockIds.length }), "success");
    } catch (error) {
      if (aborted(error)) return;
      notify(moveRefusalWords(error, t(copy ? "pageTreeItem:couldntCopyBlocks" : "pageTreeItem:couldntMoveBlocks")), "error");
    }
  }

  return { canDropPage, canDropBlocks, dropPage, dropBlocks };
}
