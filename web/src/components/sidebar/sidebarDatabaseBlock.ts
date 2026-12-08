import { blockInPlace, type ContentGraph, type GraphBlock, type GraphBlockMove, type GraphOperation } from "@/contentGraph";
import { blockPlaces } from "@/components/editor/blockMoveHistory";
import { confirmBlockRemoval } from "@/components/editor/databaseBlockRemoval";
import { requestEditorBlockCommand } from "@/components/editor/editorCommands";
import { removeEditorBlocks } from "@/components/editor/editorGraphModel";
import { choosePageBlocks } from "@/components/editor/pageUndo";
import { collectContentGraphStructure } from "@/lib/authenticatedContentGraph";
import { createBlockMoveService } from "@/lib/blockMoveService";
import { sendContentGraphChange } from "@/lib/contentGraphSend";
import { afterPageMade } from "@/lib/pagesNotYetMade";
import { announcePageVisitsChanged } from "@/components/library/useLibraryData";
import type { Session } from "@/types";

/**
 * A sidebar database row's menu, open, chooses its database's block in the
 * page open beside, which stays chosen once the menu closes, by Escape or a
 * choice, as Notion's (seen 2026-11-30 in Chrome at 1440 in two tabs, an
 * inline database under its page and among favorites: the block washed
 * blue with the menu open and after it). Where its page isn't open, nothing.
 */
export function chooseDatabaseBlock(pageId: string, blockId: string) {
  choosePageBlocks(pageId, [blockId]);
}

/**
 * A sidebar database's "복제 ›": a copy right under it on its page, with
 * its rows or without them, as Notion's (seen 2026-11-30: "w3094 qzx db
 * (1)" under the original, in the tree too). Where its page is open, its
 * own block menu's command makes it, a step of that page's history.
 */
export async function duplicateSidebarDatabase(session: Session, pageId: string, block: Pick<GraphBlock, "id" | "parentId">, withoutContent: boolean) {
  if (requestEditorBlockCommand(block.id, withoutContent ? "duplicateWithoutContent" : "duplicate")) return;
  await createBlockMoveService(session).copy({
    blockId: block.id, destinationPageId: pageId, sourcePageId: pageId, withoutContent,
    placeAfter: block.id, ...(block.parentId ? { placeParent: block.parentId } : {}),
  });
}

/**
 * A sidebar database's "휴지통으로 이동": asked first, as its block's own
 * removal asks ("데이터베이스를 휴지통으로 이동하시겠어요?", Notion's, seen
 * 2026-11-30 from the sidebar too), then its block leaves its page, kept for
 * a server out of reach, and its pages go to the trash with it. False when
 * the question was cancelled.
 */
export async function trashSidebarDatabase(session: Session, pageId: string, graph: ContentGraph, blockId: string) {
  if (!await confirmBlockRemoval(graph, [blockId])) return false;
  await sendContentGraphChange(session, pageId, removeEditorBlocks(graph, [blockId]).operations);
  // Gone, it leaves the recent pages, the library's too, as Notion's (seen 2026-12-08).
  announcePageVisitsChanged();
  return true;
}

/**
 * A database's "보관" or "보관 취소" from a list's row of it — a sidebar
 * row's menu, the library's: its block is marked archived, or no longer.
 */
export function databaseArchiveOperations(block: GraphBlock, archived: boolean): GraphOperation[] {
  const content = { ...block.content };
  if (archived) content.archived = true; else delete content.archived;
  return [{ kind: "upsertBlock", block: blockInPlace({ ...block, content }) }];
}

/** A database a page's body holds, by its block and the page holding it. */
export type DatabaseBlockOnPage = { containerId: string; pageId: string };

/**
 * Databases a page's body holds moved from a list's row of them — a sidebar
 * row's "옮기기", the library's — onto a page, one after another, each last
 * there as the server's block move puts it. Answers what puts them back, as
 * the notice's "실행 취소" does: each onto the page it left, right after the
 * block it followed there, the one it followed going back first (blockPlaces).
 */
export async function moveDatabaseBlocks(session: Session, databases: readonly DatabaseBlockOnPage[], destinationPageId: string) {
  const going = databases.filter((database) => database.pageId !== destinationPageId);
  const places = new Map<string, GraphBlockMove>();
  for (const pageId of new Set(going.map((database) => database.pageId))) {
    const read = await collectContentGraphStructure(session, pageId).catch(() => null);
    const ids = going.flatMap((database) => (database.pageId === pageId ? [database.containerId] : []));
    if (read) for (const place of blockPlaces(read.graph, ids)) places.set(place.blockId, place);
  }
  await afterPageMade(destinationPageId);
  const moves = createBlockMoveService(session);
  for (const { containerId, pageId } of going) await moves.move({ blockId: containerId, destinationPageId, sourcePageId: pageId });
  return async () => {
    const left = [...going];
    while (left.length > 0) {
      const waiting = new Set(left.map((database) => database.containerId));
      const [{ containerId, pageId }] = left.splice(Math.max(0, left.findIndex((database) => !waiting.has(places.get(database.containerId)?.afterId ?? ""))), 1);
      const place = places.get(containerId);
      await moves.move({ blockId: containerId, destinationPageId: pageId, sourcePageId: destinationPageId,
        ...(place ? { arrivalChange: [{ kind: "moveBlock", move: place } satisfies GraphOperation] } : {}) });
    }
  };
}
