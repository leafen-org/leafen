import type { ContentGraph, GraphOperation } from "@/contentGraph";
import { editorBlockById, editorBlockChildrenNow, siblingPlace } from "./editorBlockIndex";

/** Where a move puts a block: its parent, and the block it goes after (null, or one that isn't there: first). */
type MovedTo = { parentId: string | null; afterId: string | null };

/**
 * Moves of a page's blocks, made one after another as each would be made
 * alone: a move sees the ones before it. The page is read once and
 * written once, in `done`, however many blocks move — a move works among the
 * blocks beside the two places alone. Each made by itself went over the
 * whole page several times: a toggle's 3,000 lines let out as it turned into
 * code held the tab for some twenty seconds (2026-12-13).
 */
export function editorBlockMoves(graph: ContentGraph) {
  const operations: GraphOperation[] = [];
  const moved = new Map<string, MovedTo>();
  // The parents whose blocks were read: their first and last, and beside each of their blocks the one before and after it.
  const ends = new Map<string | null, { first: string | null; last: string | null }>();
  const before = new Map<string, string | null>(), after = new Map<string, string | null>();
  // The parents blocks went to, whose blocks take places anew.
  const taking = new Set<string | null>();

  /** The parent a block has now; undefined for a block the page doesn't have. */
  const parentOf = (id: string) => moved.has(id) ? moved.get(id)!.parentId : editorBlockById(graph, id)?.parentId;

  function endsOf(parentId: string | null) {
    const read = ends.get(parentId);
    if (read) return read;
    const siblings = editorBlockChildrenNow(graph, parentId);
    siblings.forEach((block, index) => {
      before.set(block.id, siblings[index - 1]?.id ?? null);
      after.set(block.id, siblings[index + 1]?.id ?? null);
    });
    const made = { first: siblings[0]?.id ?? null, last: siblings.at(-1)?.id ?? null };
    ends.set(parentId, made);
    return made;
  }

  function join(parentId: string | null, left: string | null, right: string | null) {
    if (left === null) endsOf(parentId).first = right; else after.set(left, right);
    if (right === null) endsOf(parentId).last = left; else before.set(right, left);
  }

  return {
    parentOf,
    /** A parent's blocks now, in order. */
    children(parentId: string | null): string[] {
      const ids: string[] = [];
      for (let id = endsOf(parentId).first; id !== null; id = after.get(id) ?? null) ids.push(id);
      return ids;
    },
    /** A parent's last block now. */
    last: (parentId: string | null): string | null => endsOf(parentId).last,
    /** The block before one among its parent's blocks now. */
    previous(id: string): string | null {
      const parentId = parentOf(id);
      if (parentId === undefined) return null;
      endsOf(parentId);
      return before.get(id) ?? null;
    },
    /** Moves a block with what it holds; false, changing nothing, where it would go in or after itself, or isn't on the page. */
    move(blockId: string, parentId: string | null, afterId: string | null): boolean {
      const from = parentOf(blockId);
      if (from === undefined || afterId === blockId) return false;
      const above = new Set<string>();
      for (let at: string | null | undefined = parentId; at && !above.has(at); at = parentOf(at)) {
        if (at === blockId) return false;
        above.add(at);
      }
      endsOf(from);
      join(from, before.get(blockId) ?? null, after.get(blockId) ?? null);
      const to = endsOf(parentId);
      const left = afterId !== null && parentOf(afterId) === parentId ? afterId : null;
      const right = left === null ? to.first : after.get(left) ?? null;
      join(parentId, left, blockId);
      join(parentId, blockId, right);
      moved.set(blockId, { parentId, afterId });
      taking.add(parentId);
      operations.push({ kind: "moveBlock", move: { blockId, parentId, afterId } });
      return true;
    },
    /** The page with the moves made, its operations in their order. */
    done(): { graph: ContentGraph; operations: GraphOperation[] } {
      if (!operations.length) return { graph, operations: [] };
      const places = new Map<string, string>();
      for (const parentId of taking) {
        let index = 0;
        for (let id = endsOf(parentId).first; id !== null; id = after.get(id) ?? null) places.set(id, siblingPlace(index++, id));
      }
      return {
        graph: {
          ...graph,
          blocks: graph.blocks.map((block) => {
            const to = moved.get(block.id), position = places.get(block.id) ?? block.position;
            return to ? { ...block, ...to, position } : position === block.position ? block : { ...block, position };
          }),
        },
        operations: [...operations],
      };
    },
  };
}

/** Moves one block; null where it would go in or after itself, or isn't on the page. */
export function moveEditorBlock(graph: ContentGraph, blockId: string, parentId: string | null, afterId: string | null) {
  const moves = editorBlockMoves(graph);
  return moves.move(blockId, parentId, afterId) ? moves.done() : null;
}
