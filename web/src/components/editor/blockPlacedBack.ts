import type { ContentGraph, GraphBlock, GraphBlockMove } from "@/contentGraph";

/**
 * Blocks taken back, each block a move took out of its list placed right
 * after the one it stood after (`places`) as the page holds it now, or first
 * in the list: the server numbers a list's blocks again as some leave it, so
 * at the place it was drawn at a block tied with the one after it and came
 * one line off by its ID, until the page was read again.
 */
function placedBack(now: ContentGraph, drawn: readonly GraphBlock[], places: readonly GraphBlockMove[]): GraphBlock[] {
  const shownAt = new Map<string, string>();
  const positionOf = (id: string | null) => id === null ? "" : shownAt.get(id) ?? now.blocks.find((block) => block.id === id)?.position;
  for (const place of places) {
    const after = positionOf(place.afterId);
    // Right after it and before the block that follows it: a position it starts.
    if (after !== undefined) shownAt.set(place.blockId, `${after}\u0000`);
  }
  return drawn.map((block) => {
    const position = shownAt.get(block.id);
    return position === undefined ? block : { ...block, position };
  });
}

/**
 * placedBack against each graph the page takes, the same blocks while the
 * blocks they follow keep their positions, so a hold drawing them over each
 * graph finds nothing more to do. Read again meanwhile, the page's list is
 * numbered as the server numbers it, and they are placed after the blocks
 * they follow as numbered now: placed once against the page as the key found
 * it, a ⌘Z pressed before the move's own read stood each line before the
 * server's numbers, the line drawn first in the page, and so it stayed once
 * its page went back to a line, until the page was opened again
 * ("/페이지 위치:" then ⌘Z at once, the line at the top).
 */
export function placingBack(drawn: readonly GraphBlock[], places: readonly GraphBlockMove[]) {
  let placed: GraphBlock[] | null = null;
  return (now: ContentGraph) => {
    const next = placedBack(now, drawn, places);
    if (!placed || next.some((block, index) => block.position !== placed![index].position)) placed = next;
    return placed;
  };
}
