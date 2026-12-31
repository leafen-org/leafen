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
 * choice. Where its page isn't open, nothing.
 */
export function chooseDatabaseBlock(pageId: string, blockId: string) {
  choosePageBlocks(pageId, [blockId]);
}

/**
 * A sidebar database's "복제 ›": a copy right under it on its page, with
 * its rows or without them. Where its page is open, its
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
 * Takes blocks agreed to go off a page from outside its editor. One that left
 * the page while the question was open — ⌘Z on the page open beside took back
 * what made it, or someone else removed it — is gone already, which the
 * server's refusal of its removal shows: the rest go, and with none left there
 * it is done.
 */
export async function removeBlocksOfPage(session: Session, pageId: string, graph: ContentGraph, ids: readonly string[]) {
  try {
    await sendContentGraphChange(session, pageId, removeEditorBlocks(graph, ids).operations);
  } catch (error) {
    const now = (await collectContentGraphStructure(session, pageId).catch(() => null))?.graph;
    const left = now && ids.filter((id) => now.blocks.some((block) => block.id === id));
    if (!left || left.length === ids.length) throw error;
    if (left.length) await sendContentGraphChange(session, pageId, removeEditorBlocks(now, left).operations);
  }
}

/**
 * A sidebar database's "휴지통으로 이동": asked first, as its block's own
 * removal asks, then its block leaves its page, kept for
 * a server out of reach, and its pages go to the trash with it. False when
 * the question was cancelled.
 */
export async function trashSidebarDatabase(session: Session, pageId: string, graph: ContentGraph, blockId: string) {
  if (!await confirmBlockRemoval(graph, [blockId], { session, databases: [], pageOf: () => pageId })) return false;
  await removeBlocksOfPage(session, pageId, graph, [blockId]);
  // Gone, it leaves the recent pages, the library's too.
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
    // Where each stood is read before any goes: a page that can't be read
    // refuses the move, rather than "실행 취소" putting one at its page's end.
    const read = await collectContentGraphStructure(session, pageId);
    if (!read) throw new Error("The page a database is moved from couldn't be read.");
    const ids = going.flatMap((database) => (database.pageId === pageId ? [database.containerId] : []));
    for (const place of blockPlaces(read.graph, ids)) places.set(place.blockId, place);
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
