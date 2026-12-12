import { api, type SyncedBlockLocations } from "@/api";
import type { ContentGraph, GraphBlock, GraphOperation } from "@/contentGraph";
import type { Session } from "@/types";
import { confirmAction } from "../ConfirmActionDialog";
import { blockItemText } from "./blockItemLabels";
import { editorBlockById, editorBlockChildren } from "./editorBlockIndex";
import { insertEditorBlock, moveEditorBlock, removeEditorBlocks } from "./editorGraphModel";
import { syncedBlockSource } from "./syncedBlockModel";

/** An original with more copies than this loses them instead of keeping them unsynced. */
export const SYNCED_BLOCK_UNSYNC_LIMIT = 10;

/** How many copies an original has, as last read: `more` when one window did not hold them all. */
export type SyncedCopyCount = { copies: number; more: boolean };

// The copies each original was last read to have, by the original: read
// where its toolbar shows (SyncedBlockPlaces), each time the block is worked
// in, so a question about it asks at once from the press that chose it.
const counted = new Map<string, SyncedCopyCount>();

/** Keeps what was read of where an original is, for the questions that count its copies. */
export function noteSyncedCopies(originalId: string, places: SyncedBlockLocations) {
  counted.set(originalId, { copies: places.copies.length, more: places.hasMore === true });
}

/** How many copies an original has: as last read here, else read now (null when it can't be). */
export async function syncedCopyCount(session: Session, pageId: string, originalId: string): Promise<SyncedCopyCount | null> {
  const known = counted.get(originalId);
  if (known) return known;
  try {
    const places = await api.syncedBlockLocations(session, pageId, originalId);
    if (!Array.isArray(places?.copies)) return null;
    noteSyncedCopies(originalId, places);
    return counted.get(originalId) ?? null;
  } catch {
    return null;
  }
}

// The originals whose copies their reader has just agreed should go along
// (the question past ten copies), for the removal that follows the answer to
// tell the server so (takeSyncedCopiesAgreed): the server takes an original's
// copies along only where its deletion says so. An answer that no removal
// takes soon lapses.
const agreedToGo = new Map<string, number>();
const AGREEMENT_LAPSE_MS = 10_000;

/** The originals among these whose copies their reader agreed should go along, for the removal that takes them now. */
export function takeSyncedCopiesAgreed(ids: readonly string[]): ReadonlySet<string> {
  const now = performance.now();
  const taken = new Set(ids.filter((id) => now - (agreedToGo.get(id) ?? -Infinity) < AGREEMENT_LAPSE_MS));
  agreedToGo.clear();
  return taken;
}

/** Whether an original's copies go rather than stay unsynced (SYNCED_BLOCK_UNSYNC_LIMIT). */
export function syncedCopiesRemoved({ copies, more }: SyncedCopyCount) {
  return more || copies > SYNCED_BLOCK_UNSYNC_LIMIT;
}

/**
 * A copy's "동기화 해제" asks first ("동기화를 해제할까요?", a line saying the
 * blocks no longer follow the original, a red-outlined "동기화 해제" over
 * "취소").
 */
export function confirmSyncedCopyUnsync() {
  return confirmAction({ message: blockItemText("synced.unsyncTitle"), detail: blockItemText("synced.unsyncDetail"),
    confirmLabel: blockItemText("synced.unsyncAction"), danger: true, detailSm: true });
}

/**
 * An original's "동기화 모두 해제" asks first when it has copies
 * ("동기화를 모두 해제할까요?" counting the other pages, a red-outlined
 * "동기화 모두 해제"; with none it unsyncs at once);
 * with more than ten, that every copy goes instead.
 */
export function confirmSyncedUnsyncAll(count: SyncedCopyCount) {
  if (count.copies === 0 && !count.more) return Promise.resolve(true);
  return syncedCopiesRemoved(count)
    ? confirmAction({ message: blockItemText("synced.unsyncAllManyTitle"), detail: blockItemText("synced.removeAllConfirm"),
      confirmLabel: blockItemText("synced.unsyncAllManyAction"), danger: true, detailSm: true })
    : confirmAction({ message: blockItemText("synced.unsyncAllTitle"), detail: blockItemText("synced.unsyncAllDetail", { count: count.copies }),
      confirmLabel: blockItemText("synced.removeAllConfirmAction"), danger: true, detailSm: true });
}

/** The synced originals among these blocks (not what they hold), whose removal may ask first. */
export function syncedOriginalsAmong(graph: Pick<ContentGraph, "blocks">, ids: readonly string[], pageId: string) {
  return ids.map((id) => editorBlockById(graph, id))
    .filter((block): block is GraphBlock => block?.type === "synced_block" && !syncedBlockSource(block, pageId).copy);
}

/**
 * Deleting originals that have copies asks first, from the block menu and
 * the Delete key alike ("원본을 삭제할까요?", the pages they are synced to
 * counted, a red-outlined "삭제하고 블록 사본 동기화 해제"); with more than
 * ten copies, that every copy goes too, which the removal that follows tells
 * the server (takeSyncedCopiesAgreed). A cut asks the same before it takes
 * them, its copies going as they would. A copy, an original with none, and
 * one held in a block taken with it go at once — what was chosen is the
 * block holding it — and so does one whose copies can't be counted. The
 * copies then go as the server lets them (synced_block_original_deletion.go):
 * past ten, only where agreed, so an original that went unasked leaves its
 * copies as they are. True when nothing asks or the reader agrees.
 */
export async function confirmSyncedOriginalsRemoval(graph: Pick<ContentGraph, "blocks">, ids: readonly string[],
  session: Session | null, pageId: string) {
  const originals = syncedOriginalsAmong(graph, ids, pageId);
  if (!session || originals.length === 0) return true;
  const counts = await Promise.all(originals.map((block) => syncedCopyCount(session, pageId, block.id)));
  const total = counts.reduce<SyncedCopyCount>((sum, count) => ({
    copies: sum.copies + (count?.copies ?? 0), more: sum.more || count?.more === true }), { copies: 0, more: false });
  if (total.copies === 0 && !total.more) return true;
  const many = originals.filter((_, index) => { const count = counts[index]; return count && syncedCopiesRemoved(count); });
  if (!many.length) {
    return confirmAction({ message: blockItemText("synced.removeOriginalTitle"), detail: blockItemText("synced.removeOriginalDetail", { count: total.copies }),
      confirmLabel: blockItemText("synced.removeOriginalAction"), danger: true, detailSm: true });
  }
  const agreed = await confirmAction({ message: blockItemText("synced.removeOriginalManyTitle"), detail: blockItemText("synced.removeOriginalManyDetail"),
    confirmLabel: blockItemText("synced.removeOriginalManyAction"), danger: true, detailSm: true });
  if (agreed) for (const block of many) agreedToGo.set(block.id, performance.now());
  return agreed;
}

/**
 * An original unsynced from all its copies becomes the blocks it held, in
 * its place (after "동기화 모두 해제" the original's two lines are plain
 * paragraphs where it was); one that
 * held nothing becomes an empty line; past ten copies, as its reader agreed
 * (`copiesGo`), they go along. Each block moves before the last one
 * moved, the original as their anchor: the server checks a move's anchor
 * where it was.
 */
export function unwrapSyncedOriginal(graph: ContentGraph, originalId: string, copiesGo = false) {
  const original = editorBlockById(graph, originalId);
  if (!original) return null;
  let change: { graph: ContentGraph; operations: GraphOperation[] } = { graph, operations: [] };
  const children = editorBlockChildren(graph, originalId);
  if (children.length === 0) {
    const line = insertEditorBlock(graph, originalId, "paragraph");
    change = { graph: line.graph, operations: [...line.operations] };
  }
  for (const child of [...children].reverse()) {
    const moved = moveEditorBlock(change.graph, child.id, original.parentId, originalId);
    if (!moved) return null;
    change = { graph: moved.graph, operations: [...change.operations, ...moved.operations] };
  }
  const removed = removeEditorBlocks(change.graph, [originalId], copiesGo ? new Set([originalId]) : undefined);
  return { graph: removed.graph, operations: [...change.operations, ...removed.operations] };
}
