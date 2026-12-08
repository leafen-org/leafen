import type { GraphBlock } from "@/contentGraph";
import type { useOptionalProductToast } from "@/lib/productToast";
import { confirmBlockRemoval, removeBlocksAnnounced, removedDatabasePages } from "./databaseBlockRemoval";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";

/**
 * An inline database moved to the trash from its block menu on a page locked
 * for someone who may edit it: the page's lock keeps its other blocks, not
 * its databases, so the database goes as from an open page's menu — asked
 * first, its pages with it, a screen reader told — through the database's
 * writer, the page's editor being read only (Notion's, seen 2026-12-08 in
 * Chrome: "데이터베이스를 휴지통으로 이동하시겠어요?", then the database gone,
 * the page still locked).
 */
export async function trashHeldDatabase(adapter: NativeEditorGraphAdapter, block: GraphBlock,
  trash: (block: GraphBlock) => void, toast: ReturnType<typeof useOptionalProductToast>) {
  const ids = [block.id];
  const databases = removedDatabasePages(adapter.graph, ids, adapter.moveContext?.pages ?? []);
  if (!await confirmBlockRemoval(adapter.graph, ids, { session: adapter.session ?? null, databases })) return;
  removeBlocksAnnounced({ graph: adapter.graph, moveContext: adapter.moveContext, remove: () => trash(block) }, ids, (step) => step(), toast);
}
