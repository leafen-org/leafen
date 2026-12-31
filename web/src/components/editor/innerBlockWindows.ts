import type { GraphBlock } from "@/contentGraph";

/**
 * The rows standing for blocks not drawn on the pages open here
 * (InnerBlocksRow), by the block holding them, each with the way to open the
 * window that shows them: for what goes to a block by its element — a link to
 * it, a comment on it.
 */
const rows = new Map<string, () => void>();

/** Keeps a row while it stands; returns how to stop. */
export function keepInnerBlocksRow(holderId: string, open: () => void) {
  rows.set(holderId, open);
  return () => { if (rows.get(holderId) === open) rows.delete(holderId); };
}

/** Whether what this block holds stands behind a row. */
export const heldBehindRow = (blockId: string) => rows.has(blockId);

/**
 * Opens the window on the blocks around one not drawn, the nearest to it
 * standing behind a row; whether there was one. A block deeper still stands
 * behind a row of that window, which is there once it has opened.
 */
export function openInnerBlocksAround(byId: ReadonlyMap<string, GraphBlock>, blockId: string) {
  const seen = new Set<string>();
  for (let parentId = byId.get(blockId)?.parentId; parentId && !seen.has(parentId); parentId = byId.get(parentId)?.parentId) {
    seen.add(parentId);
    const open = rows.get(parentId);
    if (open) { open(); return true; }
  }
  return false;
}
