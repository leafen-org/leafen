import type { BlockMoveService } from "@/lib/blockMoveService";
import type { EditorBlockSpot } from "./editorRuntimeTypes";

/** A database block copied, whether it goes inside a block it is pasted with (`carried`), its copy keeping its name, and the request a copy it leads is asked under. */
export type CopiedDatabaseSource = { blockId: string; pageId: string; carried?: boolean; requestId?: string };

/**
 * Copies databases of one page together, on the server, into a page: one copy
 * of them all, or, refused, of none, in which what they name of each other is
 * the copy's — a relation between two of them relates the copies. Copied one
 * at a time, the second's copy went on relating to the first database.
 *
 * Each goes where `spot` says, asked before they are made for the first
 * (null) and for each once they are (its copy's ID). The copies stand one
 * after another where the first was made; `place` moves those whose place
 * isn't there. `copied` hears the copy's job.
 */
export async function copyDatabasesInPlaces(service: BlockMoveService, sources: readonly CopiedDatabaseSource[],
  { pageId, signal, spot, place, copied }: {
    pageId: string; signal: AbortSignal; spot: (index: number, blockId: string | null) => EditorBlockSpot | null;
    place: (blockId: string, spot: EditorBlockSpot) => Promise<void>; copied?: (jobId: string) => void;
  }): Promise<string[]> {
  const [first, ...rest] = sources, at = spot(0, null);
  const copy = await service.copy({ blockId: first!.blockId, followingBlockIds: rest.map((source) => source.blockId),
    carriedBlockIds: sources.filter((source) => source.carried).map((source) => source.blockId), destinationPageId: pageId,
    sourcePageId: first!.pageId, signal, requestId: first!.requestId, ...(at?.afterId ? { placeAfter: at.afterId, placeParent: at.parentId ?? "" } : {}) });
  copied?.(copy.jobId);
  const made = copy.targetBlockIds?.length === sources.length ? copy.targetBlockIds : [copy.targetBlockId];
  // Where each stands as made: the first after what it was to follow, the rest after the one before.
  let stands: EditorBlockSpot | null = at?.afterId ? at : null;
  for (const [index, id] of made.entries()) {
    const where = spot(index, id);
    if (where && !(stands && stands.parentId === where.parentId && stands.afterId === where.afterId)) {
      await place(id, where);
      stands = null;
    } else if (stands) stands = { parentId: stands.parentId, afterId: id };
  }
  return made;
}
